// Exhaustive check of the file upload form (FileUploader in app.js). It runs
// the real class through every outcome of its one multipart request, with and
// without an extra press while the request is in flight, and checks the rules
// in the file-upload-form skill after every step. See that skill before
// changing this file.
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const code = fs.readFileSync(path.join(path.dirname(fileURLToPath(import.meta.url)), "alpine-components.js"), "utf8");

function load(onSend) {
  const window = { location: { assigned: [], assign(url) { this.assigned.push(url); } } };
  const document = { querySelector: () => null, addEventListener: () => {}, createElement: () => ({ setAttribute() {}, removeAttribute() {}, classList: { add() {}, remove() {} } }) };
  class FakeXHR {
    constructor() {
      this.listeners = {};
      this.upload = { addEventListener: (name, fn) => { this.uploadListener = fn; } };
    }
    addEventListener(name, fn) { this.listeners[name] = fn; }
    open(method, url) { this.method = method; this.url = url; }
    send(body) { this.body = body; onSend(this, body); }
    emit(name) { this.listeners[name]?.(); }
    progress(loaded, total) { this.uploadListener?.({ lengthComputable: true, loaded, total }); }
  }
  class FakeDOMParser {
    parseFromString(source) {
      const alert = source.match(/<p role="alert">([^<]*)<\/p>/);
      return { querySelector: (selector) => selector === '[role="alert"]' && alert ? { textContent: alert[1] } : null };
    }
  }
  return new Function("window", "document", "XMLHttpRequest", "FormData", "DOMParser", `${code}; return window;`)(window, document, FakeXHR, FormData, FakeDOMParser);
}

function form() {
  const status = {
    textContent: "", classes: new Set(["status-line"]), attributes: { hidden: "" },
    classList: { add(c) { status.classes.add(c); }, remove(c) { status.classes.delete(c); } },
    setAttribute(k, v) { this.attributes[k] = v; }, removeAttribute(k) { delete this.attributes[k]; },
  };
  const progress = {
    value: 0, attributes: { hidden: "" },
    setAttribute(k, v) { this.attributes[k] = v; }, removeAttribute(k) { delete this.attributes[k]; },
  };
  const button = { disabled: false };
  const file = { files: [new File(["abc"], "a.pdf", { type: "application/pdf" })], disabled: false };
  const csrf = { value: "csrf" };
  const el = {
    dataset: { statusUploading: "Subiendo archivo...", statusSuccess: "Carga completa.", statusError: "No se pudo cargar el archivo.", statusUnknown: "Resultado desconocido.", statusChooseFile: "Elige un archivo." }, action: "/w/files",
    querySelector(sel) {
      if (sel === "button" || sel === 'button[type="submit"]') return button;
      if (sel === 'input[type="file"]') return file;
      if (sel === 'input[name="csrf"]') return csrf;
      if (sel === "[data-upload-status]") return status;
      if (sel === "[data-upload-progress]") return progress;
      return null;
    },
    appendChild: (x) => x,
  };
  return { el, status, progress, button, file };
}

// Outcomes of the one multipart POST.
const UPLOAD = ["ok", "http", "throw"];
const paths = () => UPLOAD.map((outcome) => [outcome]);

function respond(xhr, outcome) {
  if (outcome === "throw") {
    xhr.emit("error");
    return;
  }
  xhr.status = outcome === "http" ? 422 : 200;
  xhr.responseText = outcome === "http" ? '<p role="alert">Archivo demasiado grande.</p>' : "";
  xhr.emit("load");
}

function checkRules(f, { disabled, error, progressHidden }, label) {
  assert.equal(f.button.disabled, disabled, `${label}: button disabled`);
  assert.equal(f.file.disabled, disabled, `${label}: file input disabled`);
  assert.ok(f.status.textContent, `${label}: empty status`);
  assert.ok(!("hidden" in f.status.attributes), `${label}: status hidden`);
  assert.equal(f.status.classes.has("error"), error, `${label}: error style`);
  assert.equal("hidden" in f.progress.attributes, progressHidden, `${label}: progress visibility`);
}

const flush = () => new Promise((r) => setImmediate(r));

for (const outcomes of paths()) {
  for (let presses = 0; presses < 1 << outcomes.length; presses++) {
    const label = `${outcomes.join(">")} extra-press-mask=${presses}`;
    test(`upload form: ${label}`, { timeout: 5000 }, async () => {
      const calls = [];
      const release = [];
      const window = load((xhr) => {
        calls.push(xhr);
        const stage = calls.length - 1;
        release.push(() => respond(xhr, outcomes[stage]));
      });
      const f = form();
      const u = new window.FileUploader(f.el);
      const run = u.handleSubmit({ preventDefault() {} });
      for (let stage = 0; stage < outcomes.length; stage++) {
        for (let i = 0; i < 20 && calls.length <= stage; i++) await flush();
        assert.equal(calls.length, stage + 1, `${label}: request ${stage} never started`);
        assert.equal(calls[stage].method, "POST", `${label}: upload method`);
        assert.equal(calls[stage].url, "/w/files", `${label}: upload endpoint`);
        assert.ok(calls[stage].body instanceof FormData, `${label}: multipart request body`);
        assert.equal(calls[stage].body.get("csrf"), "csrf", `${label}: CSRF token`);
        assert.equal(calls[stage].body.get("file").name, "a.pdf", `${label}: selected file`);
        checkRules(f, { disabled: true, error: false, progressHidden: true }, label);
        calls[stage].progress(25, 100);
        assert.equal(f.progress.value, 25, `${label}: byte progress value`);
        checkRules(f, { disabled: true, error: false, progressHidden: false }, label);
        assert.match(f.status.textContent, /25%/, `${label}: visible percentage`);
        calls[stage].progress(30, 100);
        assert.equal(f.progress.value, 30, `${label}: progress bar tracks each computable event`);
        checkRules(f, { disabled: true, error: false, progressHidden: false }, label);
        assert.match(f.status.textContent, /25%/, `${label}: live status only announces each quarter`);
        if (presses & (1 << stage)) {
          u.handleSubmit({ preventDefault() {} });
          assert.equal(calls.length, stage + 1, `${label}: extra press during request ${stage} sent a request`);
        }
        release[stage]();
        await flush();
        checkRules(f, { disabled: outcomes[stage] !== "http", error: outcomes[stage] !== "ok", progressHidden: true }, label);
      }
      await run;
      const success = outcomes[0] === "ok";
      checkRules(f, { disabled: outcomes[0] !== "http", error: !success, progressHidden: true }, label);
      if (success) assert.equal(f.status.textContent, "Carga completa.", label);
      assert.deepEqual(window.location.assigned, success ? ["/w/files"] : [], label);
      if (outcomes[0] === "throw") {
        assert.equal(f.status.textContent, "Resultado desconocido.", label);
        await u.handleSubmit({ preventDefault() {} });
        assert.equal(calls.length, 1, `${label}: unknown outcome must not start another upload`);
      } else if (!success) {
        assert.equal(f.status.textContent, "Archivo demasiado grande.", label);
        const before = calls.length;
        const retry = u.handleSubmit({ preventDefault() {} });
        assert.equal(calls.length, before + 1, `${label}: retry did not start a new upload`);
        checkRules(f, { disabled: true, error: false, progressHidden: true }, label);
        respond(calls.at(-1), "ok");
        await retry;
      }
    });
  }
}

test("upload form: pressing with no file shows a localized error and sends nothing", async () => {
  const window = load(() => assert.fail("no-file submit started a request"));
  const f = form();
  f.file.files = [];
  const u = new window.FileUploader(f.el);
  await u.handleSubmit({ preventDefault() {} });
  assert.equal(f.status.textContent, "Elige un archivo.");
  checkRules(f, { disabled: false, error: true, progressHidden: true }, "no file");
});

test("upload form: fallback phase copy remains available without localized page data", async () => {
  let request;
  const window = load((xhr) => { request = xhr; });
  const f = form();
  f.el.dataset = {};
  const u = new window.FileUploader(f.el);
  const pending = u.handleSubmit({ preventDefault() {} });
  assert.equal(f.status.textContent, "Uploading file...");
  request.emit("error");
  await pending;
  assert.equal(f.status.textContent, "Upload outcome unknown. Check your files before retrying.");
});
