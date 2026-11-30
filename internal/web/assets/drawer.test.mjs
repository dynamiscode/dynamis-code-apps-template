import test from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";

const { pageBehaviors } = createRequire(import.meta.url)("./alpine-components.js");

test("mobile drawer moves and contains focus, then restores it on close", () => {
	const originalDocument = globalThis.document;
	const originalWindow = globalThis.window;
	const originalAnimationFrame = globalThis.requestAnimationFrame;
	const document = { activeElement: null };
	const focusable = () => ({ getClientRects: () => [1], focus() { document.activeElement = this; } });
	let desktop = false;
	const close = Object.assign(focusable(), { getClientRects: () => desktop ? [] : [1] }), last = focusable();
	const opener = Object.assign(focusable(), { expanded: "false", setAttribute(_name, value) { this.expanded = value; } });
	const box = { checked: false }, content = { inert: false };
	const sidebar = { querySelector: () => close, querySelectorAll: () => [close, last] };
	const nodes = { "app-drawer": box, "app-drawer-content": content, "app-drawer-navigation": sidebar, "app-drawer-button": opener };
	document.getElementById = (id) => nodes[id];
	globalThis.document = document;
	globalThis.window = { matchMedia: () => ({ matches: desktop }) };
	globalThis.requestAnimationFrame = (callback) => callback();
	try {
		const behavior = pageBehaviors();
		behavior.toggleDrawer();
		assert.equal(box.checked, true);
		assert.equal(content.inert, true);
		assert.equal(opener.expanded, "true");
		assert.equal(document.activeElement, close);
		let prevented = false;
		behavior.trapDrawerFocus({ shiftKey: true, preventDefault() { prevented = true; } });
		assert.equal(prevented, true);
		assert.equal(document.activeElement, last);
		behavior.closeDrawer();
		assert.equal(box.checked, false);
		assert.equal(content.inert, false);
		assert.equal(opener.expanded, "false");
		assert.equal(document.activeElement, opener);
		behavior.toggleDrawer();
		desktop = true;
		behavior.closeDrawerOnDesktop();
		assert.equal(box.checked, false);
		assert.equal(document.activeElement, last);
		desktop = false;
		let pending;
		globalThis.requestAnimationFrame = (callback) => { pending = callback; };
		behavior.toggleDrawer();
		behavior.closeDrawer();
		pending();
		assert.equal(document.activeElement, opener);
	} finally {
		globalThis.document = originalDocument;
		globalThis.window = originalWindow;
		globalThis.requestAnimationFrame = originalAnimationFrame;
	}
});
