import { accessSync, constants, existsSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";

const require = createRequire(new URL("../frontend/package.json", import.meta.url));
const { chromium } = require("playwright");

export const VIEWPORT = { width: 1280, height: 900 };
export const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

export async function launchBrowser() {
  let executablePath = process.env.CHROME_PATH;
  if (!executablePath && !existsSync(chromium.executablePath())) {
    const candidates = [
      "/opt/google/chrome/chrome",
      "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
      ...(process.env.PATH || "").split(path.delimiter).filter(Boolean).flatMap((dir) =>
        ["chromium", "chromium-browser", "google-chrome", "google-chrome-stable"].map((name) => path.join(dir, name))),
    ];
    executablePath = candidates.find((candidate) => {
      try {
        accessSync(candidate, constants.X_OK);
        return true;
      } catch {
        return false;
      }
    });
  }
  return chromium.launch({
    ...(executablePath ? { executablePath } : {}),
    args: ["--no-sandbox", "--disable-gpu", "--hide-scrollbars", "--mute-audio"],
  });
}

export async function settle(page) {
  try {
    await Promise.race([
      page.evaluate(() => document.fonts.ready),
      sleep(5000),
    ]);
  } catch {
    // Fonts may be unavailable; the fixed delay still applies.
  }
  await sleep(300);
}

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

export async function signIn(page, baseUrl, email, password) {
  await page.goto(`${baseUrl}/login`);
  await page.locator("#email").waitFor({ state: "attached" });
  await page.locator("#email").fill(email);
  await page.locator("#password").fill(password);
  await page.locator('form:has(#email) button[type="submit"]').click();
  try {
    await page.waitForFunction(() => location.pathname !== "/login", null, { timeout: 15000 });
  } catch {
    const body = await page.evaluate(() => document.body?.innerText?.slice(0, 300) ?? "").catch(() => "");
    throw new Error(`sign-in did not leave /login (still at ${new URL(page.url()).pathname}): ${body.replace(/\s+/g, " ").trim()}`);
  }
  return new URL(page.url()).pathname;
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
