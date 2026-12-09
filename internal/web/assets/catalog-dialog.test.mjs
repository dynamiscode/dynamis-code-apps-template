import test from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";

const { wireCatalogDialog } = createRequire(import.meta.url)("./alpine-components.js");

test("catalog dialog handles a replaced create link without duplicate handlers", () => {
	let shown = 0, closed = 0, focused = 0;
	const handlers = new Map();
	const listen = (name) => (type, handler) => handlers.set(`${name}:${type}`, [...(handlers.get(`${name}:${type}`) || []), handler]);
	const dialog = { dataset: {}, open: false, showModal: () => shown++, close: () => closed++, querySelector: () => null, addEventListener: listen("dialog") };
	let open = { focus: () => { throw new Error("stale opener focused"); } };
	const cancel = { addEventListener: listen("cancel") };
	const root = { addEventListener: listen("root"), querySelector: (selector) => ({ "[data-catalog-dialog]": dialog, "[data-catalog-create]": open, "[data-catalog-cancel]": cancel })[selector] };
	wireCatalogDialog(root);
	wireCatalogDialog(root);
	open = { closest: (selector) => selector === "[data-catalog-create]" ? open : null, focus: () => focused++ };
	let prevented = false;
	for (const handler of handlers.get("root:click")) handler({ target: open, preventDefault() { prevented = true; } });
	for (const handler of handlers.get("cancel:click")) handler({ detail: 1, preventDefault() {} });
	for (const handler of handlers.get("dialog:close")) handler();
	assert.equal(prevented, true);
	assert.deepEqual([shown, closed, focused], [1, 1, 1]);
});

test("Enter opens the catalog dialog without its default form submission", () => {
	const handlers = new Map();
	const listen = (name) => (type, handler) => handlers.set(`${name}:${type}`, handler);
	let shown = 0;
	const dialog = { dataset: {}, showModal: () => shown++, addEventListener: listen("dialog") };
	const open = { closest: (selector) => selector === "[data-catalog-create]" ? open : null };
	const cancel = { addEventListener: listen("cancel") };
	const root = { addEventListener: listen("root"), querySelector: (selector) => ({ "[data-catalog-dialog]": dialog, "[data-catalog-create]": open, "[data-catalog-cancel]": cancel })[selector] };
	wireCatalogDialog(root);
	let prevented = false;
	handlers.get("root:keydown")({ key: "Enter", target: open, preventDefault() { prevented = true; } });
	assert.equal(prevented, true);
	assert.equal(shown, 1);
});

test("catalog create link keeps native fallback without modal support", () => {
	const dialog = { dataset: {} };
	const open = {};
	const cancel = {};
	const root = { querySelector: (selector) => ({ "[data-catalog-dialog]": dialog, "[data-catalog-create]": open, "[data-catalog-cancel]": cancel })[selector], addEventListener() { throw new Error("fallback was intercepted"); } };
	wireCatalogDialog(root);
});

test("catalog dialog protects dirty drafts on cancel, backdrop and Escape", () => {
	const handlers = new Map();
	const listen = (name) => (type, handler) => handlers.set(`${name}:${type}`, [...(handlers.get(`${name}:${type}`) || []), handler]);
	const fire = (name, event) => { for (const handler of handlers.get(name) || []) handler(event); };
	const form = { dataset: { dirty: "true" } };
	let closed = 0, confirmations = 0, focused = 0, allowed = false;
	const input = { focus() { focused++; } };
	const dialog = { dataset: { catalogDiscardMessage: "Unsaved changes" }, showModal() {}, close() { closed++; }, querySelector: () => form, addEventListener: listen("dialog") };
	const cancel = { addEventListener: listen("cancel") };
	const root = { addEventListener: listen("root"), querySelector: (selector) => ({ "[data-catalog-dialog]": dialog, "[data-catalog-create]": {}, "[data-catalog-cancel]": cancel })[selector] };
	const originalWindow = globalThis.window, originalDocument = globalThis.document;
	globalThis.window = { confirm(message) { assert.equal(message, "Unsaved changes"); confirmations++; return allowed; } };
	globalThis.document = { activeElement: input };
	try {
		wireCatalogDialog(root);
		wireCatalogDialog(root);
		const backdrop = { closest: (selector) => selector === "[data-catalog-backdrop]" ? backdrop : null };
		for (const [name, event] of [
			["cancel:click", { detail: 1, preventDefault() {} }],
			["dialog:click", { detail: 1, target: backdrop, preventDefault() {} }],
			["dialog:cancel", { preventDefault() {} }],
		]) {
			fire("dialog:pointerdown", {});
			fire(name, event);
		}
		assert.deepEqual([confirmations, closed, focused], [3, 0, 3]);
		allowed = true;
		fire("dialog:cancel", { preventDefault() {} });
		assert.deepEqual([confirmations, closed], [4, 1]);
		form.dataset.dirty = "";
		fire("dialog:click", { target: dialog, preventDefault() {} });
		assert.deepEqual([confirmations, closed], [4, 2]);
	} finally {
		if (originalWindow === undefined) delete globalThis.window;
		else globalThis.window = originalWindow;
		if (originalDocument === undefined) delete globalThis.document;
		else globalThis.document = originalDocument;
	}
});
