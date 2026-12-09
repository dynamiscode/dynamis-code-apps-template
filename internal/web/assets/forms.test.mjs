// Exhaustive checks of the pure evaluators in forms.js. Each test enumerates
// every input in a stated bound and checks a rule from the form-field-input,
// form-drafts, form-wizard, or async-feedback skill.
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const forms = require("./alpine-components.js").core;

// Every string over `alphabet` up to `max` characters.
function* strings(alphabet, max) {
  let level = [""];
  yield "";
  for (let n = 1; n <= max; n++) {
    const next = [];
    for (const prefix of level) for (const c of alphabet) { next.push(prefix + c); yield prefix + c; }
    level = next;
  }
}

// Go's normalizeTOTPCode (internal/identity/mfa.go): drop spaces, dashes, tabs.
const goTOTP = (s) => s.replace(/[ \t-]/g, "");
// Go's normalizeRecoveryCode: strings.ToUpper(strings.Join(strings.Fields(s), "")).
const goRecovery = (s) => s.split(/\s+/).join("").toUpperCase();

test("password meter: a score above 0 only for passwords the server accepts", () => {
  const classes = ["a", "B", "7", "!"];
  for (let mask = 1; mask < 16; mask++) {
    const pool = classes.filter((_, i) => mask & (1 << i));
    let previous = 0;
    for (let length = 0; length <= 40; length++) {
      const value = Array.from({ length }, (_, i) => pool[i % pool.length]).join("");
      const score = forms.passwordStrength(value);
      assert.ok(score >= 0 && score <= 4, `${value}: score ${score}`);
      assert.equal(score > 0, length >= 12, `${value}: score ${score} at length ${length}`);
      if (pool.length > 1) assert.ok(score >= previous, `${value}: score fell from ${previous} to ${score}`);
      previous = score;
    }
  }
  for (const c of ["a", "Z", "1", "!"]) assert.ok(forms.passwordStrength(c.repeat(40)) <= 1, `repeated ${c}`);
  for (const [value, accepted] of [
    ["é".repeat(5), false], ["é".repeat(6), true],
    ["😀".repeat(2), false], ["😀".repeat(3), true], ["a".repeat(1024), true],
    ["a".repeat(1025), false], ["é".repeat(512), true], ["é".repeat(513), false],
    ["😀".repeat(256), true], ["😀".repeat(257), false],
  ]) assert.equal(forms.passwordStrength(value) > 0, accepted, JSON.stringify(value));
});

test("authenticator mask agrees with the server for every short input", () => {
  for (const s of strings(["1", "2", " ", "-", "a"], 8)) {
    const masked = forms.maskDigits(s, 6);
    assert.match(masked, /^\d{0,6}$/, `${JSON.stringify(s)} -> ${masked}`);
    const server = goTOTP(s);
    // Whatever the server accepts as a 6-digit code, the mask sends unchanged.
    if (/^\d{6}$/.test(server)) assert.equal(masked, server, JSON.stringify(s));
  }
  for (const input of ["123 456", "123-456", "1a2 3-456"]) {
    let value = "";
    for (const char of input) value = forms.maskDigits(value + char, 6);
    assert.equal(value, "123456", input);
  }
});

test("recovery mask equals the server normalizer for every short input", () => {
  for (const s of strings(["a", "B", "-", "_", " ", "\t"], 6)) {
    assert.equal(forms.maskUpper(s), goRecovery(s), JSON.stringify(s));
  }
});

test("draft decision: restore unless the server accepted the submit", () => {
  for (const stored of [null, { submitted: false }, { submitted: true }]) {
    for (const pageHasError of [false, true]) {
      const action = forms.draftAction(stored, pageHasError);
      if (!stored) assert.equal(action, "none");
      else if (stored.submitted && !pageHasError) assert.equal(action, "discard");
      else assert.equal(action, "restore", JSON.stringify({ stored, pageHasError }));
    }
  }
});

test("dirty check: dirty exactly when any field differs from its first value", () => {
  const initial = [["x", ""], ["y", false]];
  for (const [current, expected] of [
    [[["x", ""], ["y", false]], false],
    [[["x", "a"], ["y", false]], true],
    [[["x", ""], ["y", true]], true],
    [[["x", "a"], ["y", true]], true],
    [[["x", false], ["y", false]], true],
    [[["x", ""], ["y", ""]], true],
  ]) {
    assert.equal(forms.isDirty(initial, current), expected, JSON.stringify(current));
  }
  assert.equal(forms.isDirty([["x", "a"], ["y", true]], [["x", "a"], ["y", true]]), false);
  assert.equal(forms.isDirty([["x", "a"], ["y", true]], [["x", ""], ["y", true]]), true);
  assert.equal(forms.isDirty([["x", "a"], ["y", true]], [["x", "a"], ["y", false]]), true);
});

test("notes show unsaved feedback and warn only when leaving an unsaved form", () => {
  const documentEvents = {}, windowEvents = {};
  const status = { hidden: true };
  class Element {
    hasAttribute(name) { return this.getAttribute?.(name) != null; }
  }
  class HTMLSelectElement extends Element {}
  class HTMLFormElement extends Element {
    constructor(rejected = false) {
      super();
      this.dataset = {};
      this.rejected = rejected;
      this.elements = [];
    }
    matches(selector) { return selector === "[data-dirty-track], [data-unsaved-warning]"; }
    hasAttribute(name) { return name === "data-dirty-on-load" && this.rejected; }
    querySelector(selector) { return selector === "[data-dirty-status]" ? status : null; }
    querySelectorAll() { return []; }
  }
  const form = new HTMLFormElement();
  const field = Object.assign(new Element(), {
    form, tagName: "TEXTAREA", name: "notes", type: "textarea", value: "Saved notes",
    dataset: {}, willValidate: false, getAttribute: () => null, matches: () => false
  });
  form.elements.push(field);
  const document = {
    querySelector: () => null,
    querySelectorAll: (selector) => selector === "form" || selector === "form[data-unsaved-warning]" ? [form] : [],
    addEventListener: (name, listener) => (documentEvents[name] ||= []).push(listener)
  };
  const window = {
    sessionStorage: { setItem() {}, removeItem() {} },
    addEventListener: (name, listener) => (windowEvents[name] ||= []).push(listener)
  };
  const module = { exports: {} };
  const source = readFileSync(new URL("./alpine-components.js", import.meta.url), "utf8");
  new Function("module", "window", "document", "Element", "HTMLFormElement", "HTMLSelectElement", "setTimeout", source)(
    module, window, document, Element, HTMLFormElement, HTMLSelectElement, () => {}
  );
  module.exports.wireForms();
  const fire = (listeners, name, event) => (listeners[name] || []).forEach((listener) => listener(event));
  const leavesWithWarning = () => {
    const event = { prevented: false, preventDefault() { this.prevented = true; } };
    fire(windowEvents, "beforeunload", event);
    return event.prevented;
  };
  assert.equal(status.hidden, true);
  assert.equal(leavesWithWarning(), false);
  field.value = "Changed notes";
  fire(documentEvents, "input", { target: field });
  assert.equal(status.hidden, false);
  assert.equal(leavesWithWarning(), true);
  field.value = "Saved notes";
  fire(documentEvents, "input", { target: field });
  assert.equal(status.hidden, true);
  assert.equal(leavesWithWarning(), false);
  field.value = "Changed notes";
  fire(documentEvents, "input", { target: field });
  fire(documentEvents, "submit", { target: form });
  assert.equal(leavesWithWarning(), false);
});

test("a completed htmx submission does not leave the form busy", () => {
  const listeners = {}, timers = [];
  class Element {}
  class HTMLSelectElement extends Element {}
  class HTMLFormElement extends Element {
    constructor() {
      super();
      this.dataset = {};
      this.elements = [];
      this.attributes = {};
      this.isConnected = true;
      this.button = {
        dataset: {}, disabled: false, hasAttribute: () => true,
        querySelector: () => null
      };
    }
    matches() { return false; }
    querySelector() { return null; }
    querySelectorAll(selector) { return selector === "button:not([type=button])" ? [this.button] : []; }
    setAttribute(name, value) { this.attributes[name] = value; }
    removeAttribute(name) { delete this.attributes[name]; }
  }
  const form = new HTMLFormElement();
  const document = {
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: (name, listener) => (listeners[name] ||= []).push(listener)
  };
  const window = {
    sessionStorage: { setItem() {}, removeItem() {} },
    addEventListener() {}
  };
  const module = { exports: {} };
  const source = readFileSync(new URL("./alpine-components.js", import.meta.url), "utf8");
  new Function("module", "window", "document", "Element", "HTMLFormElement", "HTMLSelectElement", "setTimeout", "clearTimeout", source)(
    module, window, document, Element, HTMLFormElement, HTMLSelectElement, (callback) => (timers.push(callback), timers.length), () => {}
  );
  module.exports.wireForms();
  const fire = (name, event) => (listeners[name] || []).forEach((listener) => listener(event));
  const submit = () => fire("submit", { target: form });
  const finish = () => fire("htmx:finally:request", {
    detail: { ctx: { sourceElement: form, response: { status: 200 } } }
  });

  submit();
  finish();
  timers.shift()();
  assert.equal(form.dataset.submitting, "");
  assert.equal(form.attributes["aria-busy"], undefined);

  submit();
  timers.shift()();
  assert.equal(form.attributes["aria-busy"], "true");
  finish();
  assert.equal(form.attributes["aria-busy"], undefined);

  submit();
  finish();
  submit();
  timers.shift()();
  timers.shift()();
  assert.equal(form.button.disabled, true);
  finish();
  assert.equal(form.button.disabled, false);
});

test("canceling a saved view keeps its button usable without allowing duplicate submissions", () => {
  const documentEvents = {}, windowEvents = {}, timers = [];
  class Element {}
  class HTMLSelectElement extends Element {}
  class HTMLFormElement extends Element {
    constructor(view = false) {
      super();
      this.view = view;
      this.dataset = {};
      this.elements = [];
      this.attributes = {};
      this.button = { dataset: {}, disabled: false, hasAttribute: () => true, querySelector: () => null };
    }
    matches(selector) { return this.view && selector === ".list-view-apply"; }
    querySelector() { return null; }
    querySelectorAll(selector) { return selector === "button:not([type=button])" ? [this.button] : []; }
    setAttribute(name, value) { this.attributes[name] = value; }
    removeAttribute(name) { delete this.attributes[name]; }
  }
  const form = new HTMLFormElement(true);
  const draft = new HTMLFormElement();
  draft.dataset.dirty = "true";
  let accept = false, confirmations = 0;
  const document = {
    querySelector: () => null,
    querySelectorAll: (selector) => selector === "form[data-unsaved-warning]" ? [draft] : [],
    addEventListener: (name, listener) => (documentEvents[name] ||= []).push(listener)
  };
  const window = {
    confirm: () => (confirmations++, accept),
    sessionStorage: { setItem() {}, removeItem() {} },
    addEventListener: (name, listener) => (windowEvents[name] ||= []).push(listener)
  };
  const module = { exports: {} };
  const source = readFileSync(new URL("./alpine-components.js", import.meta.url), "utf8");
  new Function("module", "window", "document", "Element", "HTMLFormElement", "HTMLSelectElement", "setTimeout", "clearTimeout", source)(
    module, window, document, Element, HTMLFormElement, HTMLSelectElement, (callback) => (timers.push(callback), timers.length), () => {}
  );
  module.exports.wireForms();
  const fire = (listeners, name, event) => (listeners[name] || []).forEach((listener) => listener(event));
  const submit = () => {
    const event = { target: form, prevented: false, preventDefault() { this.prevented = true; }, stopImmediatePropagation() {} };
    fire(documentEvents, "submit", event);
    return event.prevented;
  };
  assert.equal(submit(), true);
  assert.equal(form.button.disabled, false);
  assert.notEqual(form.dataset.submitting, "true");
  assert.equal(timers.length, 0);
  accept = true;
  assert.equal(submit(), false);
  assert.equal(submit(), true);
  assert.equal(confirmations, 2);
  while (timers.length) timers.shift()();
  assert.equal(form.button.disabled, true);
  const unload = () => {
    const event = { prevented: false, preventDefault() { this.prevented = true; } };
    fire(windowEvents, "beforeunload", event);
    return event.prevented;
  };
  assert.equal(unload(), false);
  assert.equal(unload(), true);

  form.dataset.submitting = "";
  assert.equal(submit(), false);
  fire(documentEvents, "keydown", { key: "Tab" });
  assert.equal(unload(), true);
});

test("wizard: never skips a step and moves forward only from a valid step", () => {
  const positions = [
    [[0, 0]],
    [[0, 1], [0, 1]],
    [[0, 1], [0, 2], [1, 2]],
    [[0, 1], [0, 2], [1, 3], [2, 3]],
    [[0, 1], [0, 2], [1, 3], [2, 4], [3, 4]],
    [[0, 1], [0, 2], [1, 3], [2, 4], [3, 5], [4, 5]],
  ];
  for (const [index, steps] of positions.entries()) {
    for (const [step, [back, next]] of steps.entries()) {
      for (const valid of [false, true]) {
        assert.equal(forms.wizardMove(step, index + 1, "next", valid), valid ? next : step);
        assert.equal(forms.wizardMove(step, index + 1, "back", valid), back);
        assert.equal(forms.wizardMove(step, index + 1, "other", valid), step);
      }
    }
  }
});

test("realtime refresh waits while you edit", () => {
  assert.equal(forms.refreshDecision(true), "defer");
  assert.equal(forms.refreshDecision(false), "refresh");
});

test("optimistic removal: the row comes back on every failure", () => {
  assert.equal(forms.optimisticOutcome("pending"), "hidden");
  for (let status = 100; status < 200; status++) assert.equal(forms.optimisticOutcome(status), "restored", String(status));
  for (let status = 200; status < 400; status++) assert.equal(forms.optimisticOutcome(status), "removed", String(status));
  for (let status = 400; status < 600; status++) assert.equal(forms.optimisticOutcome(status), "restored", String(status));
  for (const missing of [undefined, null, 0, "timeout"]) assert.equal(forms.optimisticOutcome(missing), "restored");
});

test("lazy audit response must stay on the audit route", () => {
	const base = "https://example.test/workspaces/abc/settings/audit";
	assert.equal(forms.isAuditFragment({ ok: true, redirected: true, url: "https://example.test/login" }, base, ""), false);
	assert.equal(forms.isAuditFragment({ ok: false, redirected: false, url: `${base}?part=table` }, base, "audit-table"), false);
	assert.equal(forms.isAuditFragment({ ok: true, redirected: false, url: "https://example.test/workspaces/abc/settings/general?part=table" }, base, "audit-table"), false);
	assert.equal(forms.isAuditFragment({ ok: true, redirected: false, url: "https://example.test/other/workspaces/abc/settings/audit?part=table" }, base, "audit-table"), false);
	assert.equal(forms.isAuditFragment({ ok: true, redirected: false, url: `${base}?part=table` }, base, "HTML"), false);
	assert.equal(forms.isAuditFragment({ ok: true, redirected: false, url: `${base}?part=table` }, base, "audit-table"), true);
});

test("lazy audit loading, failure, and retry expose the current status", async () => {
  const message = { textContent: "Loading" };
  const spinner = { hidden: false };
  const status = {
    hidden: true,
    classList: { remove() { status.hidden = false; } },
    querySelector(selector) { return selector === "[data-lazy-message]" ? message : selector === ".loading" ? spinner : null; }
  };
  const box = {
    dataset: { lazySrc: "/audit?part=table" }, attributes: {}, isConnected: true, retry: null,
    setAttribute(name, value) { this.attributes[name] = value; },
    removeAttribute(name) { delete this.attributes[name]; },
    querySelector(selector) { return selector === '[role="status"]' ? status : selector === ".lazy-retry" ? this.retry : null; },
    append(button) { this.retry = button; }
  };
  let rejectRequest;
  const document = {
    querySelector(selector) { return selector === "script[data-messages]" ? { getAttribute: (name) => name === "data-msg-load-failed" ? "Failed" : "Loading" } : null; },
    querySelectorAll(selector) { return selector === "[data-lazy-src]" ? [box] : []; },
    createElement() {
      return { addEventListener(name, listener) { this.click = listener; }, remove() { box.retry = null; } };
    },
    addEventListener() {}
  };
  const window = { sessionStorage: { setItem() {}, removeItem() {} }, addEventListener() {} };
  const module = { exports: {} };
  const source = readFileSync(new URL("./alpine-components.js", import.meta.url), "utf8");
  new Function("module", "window", "document", "fetch", source)(
    module, window, document, () => new Promise((_, reject) => { rejectRequest = reject; })
  );
  module.exports.wireForms();
  assert.equal(box.attributes["aria-busy"], "true");
  assert.equal(status.hidden, false);
  assert.equal(spinner.hidden, false);
  rejectRequest(new Error("offline"));
  await Promise.resolve();
  assert.equal(box.attributes["aria-busy"], undefined);
  assert.equal(message.textContent, "Failed");
  assert.equal(spinner.hidden, true);
  assert.ok(box.retry);
  box.retry.click();
  assert.equal(box.attributes["aria-busy"], "true");
  assert.equal(message.textContent, "Loading");
  assert.equal(spinner.hidden, false);
});

test("password reveal glyph: crossed eye only when shown", () => {
	const closed = forms.revealIconPaths(false);
	const shown = forms.revealIconPaths(true);
	assert.ok(closed.includes('<circle cx="12" cy="12" r="3"/>'));
	assert.ok(!closed.includes('<line x1="1" y1="1" x2="23" y2="23"/>'));
	assert.ok(shown.includes('<line x1="1" y1="1" x2="23" y2="23"/>'));
	assert.ok(!shown.includes("<circle"));
});

test("confirmed selectors submit only after confirmation and restore canceled choices", () => {
  const { wireConfirmSelects } = require("./alpine-components.js");
  const control = () => ({
    listeners: {}, addEventListener(type, fn) { this.listeners[type] = fn; },
    fire(type, event = {}) { this.listeners[type]?.(event); },
    focus() { this.focused = true; }
  });
  const trigger = control();
  const select = Object.assign(control(), {
    selectedIndex: 0, options: [{ value: "old", textContent: "Old" }, { value: "new", textContent: "New" }],
    dispatchEvent(event) { this.lastEvent = event.type; },
    closest() { return { querySelector: () => trigger }; }
  });
  Object.defineProperties(select, {
    selectedOptions: { get() { return [this.options[this.selectedIndex]]; } },
    value: { get() { return this.options[this.selectedIndex].value; } }
  });
  const cancel = control(), accept = control(), value = {};
  const dialog = Object.assign(control(), {
    querySelector(selector) {
      return { "[data-confirm-select-value]": value, "[data-confirm-select-cancel]": cancel, "[data-confirm-select-accept]": accept }[selector];
    },
    showModal() { this.open = true; },
    close() { this.open = false; this.fire("close"); }
  });
  const fallback = { hidden: false };
  const form = {
    dataset: {}, submits: 0,
    querySelector(selector) {
      return { select, "[data-confirm-select-dialog]": dialog, "[data-confirm-select-fallback]": fallback }[selector];
    },
    requestSubmit() { this.submits++; }
  };
  const root = { querySelectorAll: () => [form] };
  wireConfirmSelects(root);
  wireConfirmSelects(root);
  assert.equal(fallback.hidden, true);
  select.fire("change");
  assert.equal(dialog.open, undefined);
  select.selectedIndex = 1;
  select.fire("change");
  assert.equal(dialog.open, true);
  assert.equal(value.textContent, "New");
  assert.equal(cancel.focused, true);
  cancel.fire("click");
  assert.equal(select.selectedIndex, 0);
  assert.equal(select.lastEvent, "input");
  assert.equal(form.submits, 0);
  assert.equal(trigger.focused, true);
  select.selectedIndex = 1;
  select.fire("change");
  dialog.close(); // Escape closes the native dialog.
  assert.equal(select.selectedIndex, 0);
  select.selectedIndex = 1;
  select.fire("change");
  dialog.fire("click", { target: dialog });
  assert.equal(select.selectedIndex, 0);
  select.selectedIndex = 1;
  select.fire("change");
  accept.fire("click");
  assert.equal(select.selectedIndex, 1);
  assert.equal(form.submits, 1);
  assert.equal(trigger.focused, true);

  const unsupportedFallback = { hidden: false };
  const unsupported = {
    dataset: {},
    querySelector(selector) {
      return { select, "[data-confirm-select-dialog]": { querySelector: dialog.querySelector }, "[data-confirm-select-fallback]": unsupportedFallback }[selector];
    }
  };
  wireConfirmSelects({ querySelectorAll: () => [unsupported] });
  assert.equal(unsupportedFallback.hidden, false);
});
