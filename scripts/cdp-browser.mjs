// Minimal zero-dependency Chrome DevTools Protocol harness shared by
// scripts/visual-regression.mjs and scripts/a11y-audit.mjs.
//
// Repo precedent: cmd/browsersmoke drives the same pages with chromedp and
// the same Chrome discovery (CHROME_PATH, Playwright cache, system Chrome).
// These scripts use Node's built-in WebSocket instead, so they need no
// playwright/puppeteer/pixelmatch installs and run offline with plain node.
import { spawn } from "node:child_process";
import { accessSync, constants, existsSync, mkdtempSync, readdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

export const VIEWPORT = { width: 1280, height: 900 };
export const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

// Chrome may still be flushing its profile dir right after SIGKILL.
function removeProfile(dir) {
  try {
    rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 150 });
  } catch {
    // best-effort temp cleanup; the OS reaps /tmp eventually
  }
}

function executableOnPath(name) {
  for (const dir of (process.env.PATH || "").split(path.delimiter)) {
    if (!dir) continue;
    const candidate = path.join(dir, name);
    try {
      accessSync(candidate, constants.X_OK);
      return candidate;
    } catch {
      // keep searching PATH
    }
  }
  return null;
}

function playwrightCacheChrome() {
  const caches = [
    path.join(process.env.HOME || "", "Library/Caches/ms-playwright"),
    path.join(process.env.HOME || "", ".cache/ms-playwright"),
  ];
  const suffixes = [
    "chrome-headless-shell-mac-arm64/chrome-headless-shell",
    "chrome-headless-shell-linux-arm64/chrome-headless-shell",
    "chrome-headless-shell-linux64/chrome-headless-shell",
    "chrome-mac/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing",
    "chrome-linux/chrome",
    "chrome-linux64/chrome",
  ];
  for (const cache of caches) {
    if (!existsSync(cache)) continue;
    for (const entry of readdirSync(cache)) {
      for (const suffix of suffixes) {
        const candidate = path.join(cache, entry, suffix);
        if (existsSync(candidate)) return candidate;
      }
    }
  }
  return null;
}

export function findChrome() {
  if (process.env.CHROME_PATH) return process.env.CHROME_PATH;
  const candidates = [
    playwrightCacheChrome(),
    "/opt/google/chrome/chrome",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    executableOnPath("chromium"),
    executableOnPath("chromium-browser"),
    executableOnPath("google-chrome"),
    executableOnPath("google-chrome-stable"),
  ];
  return candidates.find(Boolean) || null;
}

class CdpClient {
  constructor(wsUrl) {
    this.ws = new WebSocket(wsUrl);
    this.nextId = 1;
    this.pending = new Map();
    this.eventWaiters = new Map();
    this.ws.addEventListener("message", (event) => {
      const msg = JSON.parse(event.data);
      if (msg.id && this.pending.has(msg.id)) {
        const { resolve, reject, timer } = this.pending.get(msg.id);
        this.pending.delete(msg.id);
        clearTimeout(timer);
        if (msg.error) reject(new Error(msg.error.message || JSON.stringify(msg.error)));
        else resolve(msg.result);
      } else if (msg.method && this.eventWaiters.has(msg.method)) {
        const waiters = this.eventWaiters.get(msg.method);
        this.eventWaiters.delete(msg.method);
        for (const resolve of waiters) resolve(msg.params);
      }
    });
  }

  ready() {
    return new Promise((resolve, reject) => {
      this.ws.addEventListener("open", resolve, { once: true });
      this.ws.addEventListener("error", reject, { once: true });
    });
  }

  send(method, params = {}, timeoutMs = 30000) {
    const id = this.nextId++;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(id);
        reject(new Error(`CDP ${method} timed out after ${timeoutMs}ms`));
      }, timeoutMs);
      this.pending.set(id, { resolve, reject, timer });
      this.ws.send(JSON.stringify({ id, method, params }));
    });
  }

  waitForEvent(method, timeoutMs = 30000) {
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        const waiters = this.eventWaiters.get(method) || [];
        this.eventWaiters.set(method, waiters.filter((w) => w !== wrapped));
        reject(new Error(`timed out waiting for CDP event ${method}`));
      }, timeoutMs);
      const wrapped = (params) => {
        clearTimeout(timer);
        resolve(params);
      };
      const waiters = this.eventWaiters.get(method) || [];
      waiters.push(wrapped);
      this.eventWaiters.set(method, waiters);
    });
  }

  close() {
    try {
      this.ws.close();
    } catch {
      // already closed
    }
  }
}

export class CdpBrowser {
  constructor(client, child, profileDir) {
    this.client = client;
    this.child = child;
    this.profileDir = profileDir;
  }

  static async launch({ width = VIEWPORT.width, height = VIEWPORT.height } = {}) {
    const chrome = findChrome();
    if (!chrome) {
      throw new Error(
        "no Chrome/Chromium found; install Chrome or set CHROME_PATH (looked in CHROME_PATH, Playwright cache, /opt/google/chrome/chrome, /Applications/Google Chrome.app, PATH chromium/google-chrome)",
      );
    }
    const profileDir = mkdtempSync(path.join(tmpdir(), "ui-cdp-profile-"));
    const isHeadlessShell = path.basename(chrome).includes("headless-shell");
    const args = [
      "--remote-debugging-port=0",
      "--no-sandbox",
      "--disable-gpu",
      "--hide-scrollbars",
      "--mute-audio",
      `--user-data-dir=${profileDir}`,
      `--window-size=${width},${height}`,
      ...(isHeadlessShell ? [] : ["--headless=new"]),
      "about:blank",
    ];
    const child = spawn(chrome, args, { stdio: ["ignore", "pipe", "pipe"] });
    let stderr = "";
    const wsUrl = await new Promise((resolve, reject) => {
      const timer = setTimeout(() => reject(new Error(`Chrome did not report a DevTools endpoint in 20s (stderr tail: ${stderr.slice(-500)})`)), 20000);
      child.stderr.on("data", (chunk) => {
        stderr += chunk.toString();
        const match = stderr.match(/DevTools listening on (ws:\/\/\S+)/);
        if (match) {
          clearTimeout(timer);
          resolve(match[1]);
        }
      });
      child.on("error", (error) => {
        clearTimeout(timer);
        reject(new Error(`failed to launch Chrome at ${chrome}: ${error.message}`));
      });
      child.on("exit", (code) => {
        clearTimeout(timer);
        reject(new Error(`Chrome at ${chrome} exited early (code ${code}): ${stderr.slice(-500)}`));
      });
    }).catch((error) => {
      child.kill("SIGKILL");
      removeProfile(profileDir);
      throw error;
    });

    const port = new URL(wsUrl).port;
    let pageWsUrl = null;
    const deadline = Date.now() + 15000;
    while (!pageWsUrl && Date.now() < deadline) {
      try {
        const targets = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
        pageWsUrl = targets.find((t) => t.type === "page")?.webSocketDebuggerUrl || null;
      } catch {
        // DevTools HTTP endpoint not up yet
      }
      if (!pageWsUrl) await sleep(150);
    }
    if (!pageWsUrl) {
      child.kill("SIGKILL");
      removeProfile(profileDir);
      throw new Error("Chrome DevTools page target never appeared");
    }

    const client = new CdpClient(pageWsUrl);
    await client.ready();
    const browser = new CdpBrowser(client, child, profileDir);
    await client.send("Page.enable");
    await client.send("Runtime.enable");
    await client.send("Emulation.setDeviceMetricsOverride", {
      width,
      height,
      deviceScaleFactor: 1,
      mobile: false,
    });
    return browser;
  }

  async evaluate(expression, { awaitPromise = false, timeoutMs = 30000 } = {}) {
    const result = await this.client.send(
      "Runtime.evaluate",
      { expression, returnByValue: true, awaitPromise },
      timeoutMs + 5000,
    );
    if (result.exceptionDetails) {
      const detail =
        result.exceptionDetails.exception?.description || result.exceptionDetails.text || "unknown evaluation error";
      throw new Error(`page evaluation failed: ${detail}`);
    }
    return result.result?.value;
  }

  async navigate(url, timeoutMs = 30000) {
    const loaded = this.client.waitForEvent("Page.loadEventFired", timeoutMs);
    await this.client.send("Page.navigate", { url }, timeoutMs);
    await loaded;
  }

  async waitForExpr(expression, label, timeoutMs = 15000) {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      if (await this.evaluate(`Boolean(${expression})`)) return;
      await sleep(200);
    }
    throw new Error(`timed out waiting for ${label}`);
  }

  async settle() {
    try {
      await this.evaluate("document.fonts.ready.then(() => true)", { awaitPromise: true, timeoutMs: 5000 });
    } catch {
      // fonts API unavailable in this shell; fixed delay below still applies
    }
    await sleep(300);
  }

  async freezeMotion() {
    await this.evaluate(
      `(() => { const s = document.createElement("style"); s.textContent = "*,*::before,*::after{animation:none!important;transition:none!important;caret-color:transparent!important}"; document.head.appendChild(s); })()`,
    );
  }

  async type(selector, text) {
    await this.evaluate(`document.querySelector(${JSON.stringify(selector)})?.focus()`);
    await this.client.send("Input.insertText", { text });
  }

  async click(expression) {
    await this.evaluate(`(() => { ${expression} })()`);
  }

  async locationPathname() {
    return this.evaluate("location.pathname");
  }

  async screenshotPng() {
    const { data } = await this.client.send("Page.captureScreenshot", { format: "png" }, 30000);
    return Buffer.from(data, "base64");
  }

  close() {
    this.client.close();
    this.child.kill("SIGKILL");
    removeProfile(this.profileDir);
  }
}

// Fail fast with an actionable message when the app server is not running.
export async function assertServerUp(baseUrl) {
  let response;
  try {
    response = await fetch(`${baseUrl}/login`, { redirect: "manual", signal: AbortSignal.timeout(5000) });
  } catch (error) {
    throw new Error(
      `server not reachable at ${baseUrl} (${error.cause?.code || error.message}); start the frontend+API first, then rerun (see scripts/accessibility-smoke.sh for the self-contained stack)`,
    );
  }
  if (response.status >= 500) {
    throw new Error(`server at ${baseUrl} returned HTTP ${response.status} for /login; check its log before rerunning`);
  }
  return response.status;
}

// Sign in through the real login form; returns the workspace path
// (mirrors cmd/browsersmoke/accessibility.go signIn + location handling).
export async function signIn(browser, baseUrl, email, password) {
  await browser.navigate(`${baseUrl}/login`);
  await browser.waitForExpr(`document.querySelector("#email")`, "login email field");
  await browser.type("#email", email);
  await browser.type("#password", password);
  await browser.click(
    `document.querySelector('form:has(#email) button[type="submit"]')?.click()`,
  );
  try {
    await browser.waitForExpr(`location.pathname !== "/login"`, "navigation after sign-in", 15000);
  } catch {
    const body = await browser.evaluate("document.body?.innerText?.slice(0, 300) ?? ''").catch(() => "");
    throw new Error(`sign-in did not leave /login (still at ${await browser.locationPathname()}): ${body.replace(/\s+/g, " ").trim()}`);
  }
  return browser.locationPathname();
}

export function fixedRoutes(workspacePath) {
  const routes = [{ name: "login", path: "/login" }];
  if (workspacePath) {
    routes.push(
      { name: "clients", path: `${workspacePath}/clients` },
      { name: "settings", path: `${workspacePath}/settings` },
    );
  }
  return routes;
}
