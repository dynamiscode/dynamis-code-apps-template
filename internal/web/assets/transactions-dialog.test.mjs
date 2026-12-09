import test from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";

const { wireTransactionsDialog } = createRequire(import.meta.url)("./alpine-components.js");

function fixture(initiallyOpen = false) {
	const handlers = new Map();
	let focused = false;
	const listen = (name) => (type, handler) => {
		const key = `${name}:${type}`;
		handlers.set(key, [...(handlers.get(key) || []), handler]);
	};
	const dialog = {
		dataset: {}, open: initiallyOpen,
		querySelector: () => null,
		removeAttribute: () => { dialog.open = false; },
		showModal: () => { assert.equal(dialog.open, false); dialog.open = true; },
		close: () => { dialog.open = false; handlers.get("dialog:close")?.forEach((handler) => handler()); },
		addEventListener: listen("dialog"),
	};
	const open = { closest: (selector) => selector === "[data-transactions-create]" ? open : null, focus: () => { focused = true; } };
	const cancel = { addEventListener: listen("cancel") };
	const root = { addEventListener: listen("root"), querySelector: (selector) => ({ "[data-transactions-dialog]": dialog, "[data-transactions-create]": open, "[data-transactions-cancel]": cancel })[selector] };
	return { root, dialog, open, handlers, get focused() { return focused; } };
}

function click(handlers, name, target) {
	let prevented = false;
	const event = { target, preventDefault() { prevented = true; } };
	for (const handler of handlers.get(`${name}:click`) || []) handler(event);
	return prevented;
}

test("transactions dialog opens, cancels, and restores focus after repeated wiring", () => {
	const f = fixture();
	wireTransactionsDialog(f.root);
	wireTransactionsDialog(f.root);
	assert.equal(click(f.handlers, "root", f.open), true);
	assert.equal(f.dialog.open, true);
	assert.equal(click(f.handlers, "cancel"), true);
	assert.equal(f.dialog.open, false);
	assert.equal(f.focused, true);
});

test("replacement create link opens the dialog and receives focus on close", () => {
	const f = fixture();
	wireTransactionsDialog(f.root);
	let focused = false;
	const replacement = { closest: (selector) => selector === "[data-transactions-create]" ? replacement : null, focus: () => { focused = true; } };
	const query = f.root.querySelector;
	f.root.querySelector = (selector) => selector === "[data-transactions-create]" ? replacement : query(selector);
	assert.equal(click(f.handlers, "root", replacement), true);
	assert.equal(f.dialog.open, true);
	f.dialog.close();
	assert.equal(focused, true);
	assert.equal(f.focused, false);
});

test("Enter opens the transaction dialog without its default form submission", () => {
	const f = fixture();
	wireTransactionsDialog(f.root);
	wireTransactionsDialog(f.root);
	let prevented = false;
	for (const handler of f.handlers.get("root:keydown")) handler({ key: "Enter", target: f.open, preventDefault() { prevented = true; } });
	assert.equal(prevented, true);
	assert.equal(f.dialog.open, true);
	f.dialog.close();
	assert.equal(f.focused, true);
});

test("backdrop closes the transactions dialog, but clicks inside do not", () => {
	const f = fixture();
	wireTransactionsDialog(f.root);
	click(f.handlers, "root", f.open);
	const handler = f.handlers.get("dialog:click")[0];
	handler({ target: {} });
	assert.equal(f.dialog.open, true);
	handler({ target: f.dialog });
	assert.equal(f.dialog.open, false);
	assert.equal(f.focused, true);
});

test("transactions dialog promotes an open server-rendered draft to a modal", () => {
	const f = fixture(true);
	wireTransactionsDialog(f.root);
	assert.equal(f.dialog.open, true);
	f.dialog.close();
	assert.equal(f.focused, true);
});

test("server-rendered validation opens without a trigger and focuses its error", () => {
	const f = fixture(true);
	let focused = false;
	f.dialog.querySelector = (selector) => selector === '[role="alert"].error' ? { focus() { focused = true; } } : null;
	const query = f.root.querySelector;
	f.root.querySelector = (selector) => selector === "[data-transactions-create]" ? null : query(selector);
	wireTransactionsDialog(f.root);
	assert.equal(f.dialog.open, true);
	assert.equal(focused, true);
	assert.equal(click(f.handlers, "cancel"), false);
});

test("server-rendered picker autofocus takes precedence over error focus", () => {
	const f = fixture(true);
	let pickerFocused = false;
	let errorFocused = false;
	const section = { open: false, parentElement: null };
	f.dialog.contains = (element) => element === section;
	f.dialog.querySelector = (selector) => selector === "[autofocus]" ? { closest: () => section, focus() { assert.equal(f.dialog.open, true); assert.equal(section.open, true); pickerFocused = true; } } : { focus() { errorFocused = true; } };
	wireTransactionsDialog(f.root);
	assert.equal(pickerFocused, true);
	assert.equal(errorFocused, false);
});

test("transactions links retain their fallback when modal support is unavailable", () => {
	const f = fixture();
	delete f.dialog.showModal;
	wireTransactionsDialog(f.root);
	assert.equal(click(f.handlers, "root", f.open), false);
	assert.equal(click(f.handlers, "cancel"), false);
});

test("creation pencil summaries follow the draft and reveal invalid controls", () => {
	const f = fixture();
	const handlers = {};
	const input = { value: "", tagName: "INPUT", addEventListener(type, handler) { handlers[type] = handler; } };
	const summary = { textContent: "", dataset: { empty: "Not set" } };
	const field = { dataset: { transactionDraftField: "description" }, open: false, addEventListener() {}, querySelector: (selector) => selector === "[data-transaction-draft-value]" ? summary : null };
	f.root.querySelectorAll = (selector) => selector === "[data-transaction-draft-field]" ? [field] : [];
	f.root.getElementById = () => input;
	wireTransactionsDialog(f.root);
	input.value = "<draft>";
	handlers.input();
	assert.equal(summary.textContent, "<draft>");
	input.value = "";
	handlers.change();
	assert.equal(summary.textContent, "Not set");
	handlers.invalid();
	assert.equal(field.open, true);
});

test("Enter in client search submits the client picker rather than another form action", () => {
	const f = fixture();
	let handler;
	let submitted;
	let prevented = false;
	const button = {};
	const search = { form: { requestSubmit(value) { submitted = value; } }, addEventListener(type, callback) { if (type === "keydown") handler = callback; } };
	const input = { value: "", tagName: "SELECT", addEventListener() {} };
	const summary = { dataset: { empty: "Not set" } };
	const field = { dataset: { transactionDraftField: "transactions-client" }, addEventListener() {}, querySelector: (selector) => ({ "[data-transaction-draft-value]": summary, "#transactions-client-search": search, 'button[name="picker_action"][value="search"]': button })[selector] };
	f.root.querySelectorAll = (selector) => selector === "[data-transaction-draft-field]" ? [field] : [];
	f.root.getElementById = () => input;
	wireTransactionsDialog(f.root);
	handler({ key: "Enter", isComposing: false, preventDefault() { prevented = true; } });
	assert.equal(prevented, true);
	assert.equal(submitted, button);
});

test("closing transaction details restores the visible receipt link without reloading", () => {
	const previous = globalThis.window;
	let focused = "", replaced = "", removed = false;
	globalThis.window = {
		location: { href: "https://example.test/transactions?page=2&details=receipt-7#transactions-entry-details" },
		history: { state: {}, replaceState(_state, _title, href) { replaced = href; } },
	};
	const handlers = {};
	const listen = (name) => (type, handler) => { handlers[`${name}:${type}`] = handler; };
	const close = { href: "https://example.test/transactions?page=2#transactions-entries-heading", addEventListener: listen("close") };
	const link = (name, visible) => ({
		href: "https://example.test/transactions?page=2&details=receipt-7#transactions-entry-details",
		isConnected: true, getClientRects: () => visible ? [{}] : [], focus() { focused = name; },
	});
	const hidden = link("hidden", false);
	const receipt = link("receipt", true);
	const details = {
		dataset: {}, open: true, contains: () => false,
		querySelector: (selector) => selector === "[data-transactions-details-close]" ? close : null,
		removeAttribute() { this.open = false; }, showModal() { this.open = true; },
		remove() { removed = true; },
		addEventListener: listen("dialog"),
		close() { this.open = false; handlers["dialog:close"](); },
	};
	const root = {
		activeElement: null,
		querySelector: (selector) => selector === "[data-transactions-details-dialog]" ? details : null,
		querySelectorAll: (selector) => selector === "a.list-row-link, .list-row.card a.link" ? [hidden, receipt] : [],
		getElementById: () => null,
	};
	try {
		wireTransactionsDialog(root);
		assert.equal(details.open, true);
		details.close();
		assert.equal(focused, "receipt");
		assert.equal(replaced, close.href);
		assert.equal(details.open, false);
		assert.equal(removed, true);
		removed = false;
		const action = link("original action", true);
		action.closest = () => action;
		root.activeElement = action;
		details.dataset.bound = "";
		wireTransactionsDialog(root);
		let prevented = false;
		handlers["close:click"]({ preventDefault() { prevented = true; } });
		assert.equal(prevented, true);
		assert.equal(focused, "original action");
		assert.equal(removed, true);
	} finally {
		globalThis.window = previous;
	}
});
