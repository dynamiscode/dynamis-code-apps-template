import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const componentsCode = fs.readFileSync(path.join(__dirname, "alpine-components.js"), "utf8");

function loadNotifications(rootCursor, request = () => Promise.reject(new Error("offline"))) {
	const listeners = {};
	const sources = [];
	let closed = false;
	let reloads = 0;
	class FakeEventSource {
		static CONNECTING = 0;
		static OPEN = 1;
		static CLOSED = 2;
		constructor(url) {
			this.url = url;
			this.readyState = FakeEventSource.CONNECTING;
			sources.push(this);
		}
		addEventListener(name, listener) {
			(listeners[name] ??= []).push(listener);
		}
		close() {
			this.readyState = FakeEventSource.CLOSED;
			closed = true;
		}
	}
	const unreadCount = { textContent: "2" };
	const liveStatus = { textContent: "", dataset: { updated: "New notice. Refresh to see it.", disconnected: "Reconnecting.", unavailable: "Live updates unavailable. Refresh to update." } };
	const cursorNode = { dataset: { notificationCursor: "cursor /+" } };
	const rootListeners = {};
	const buttons = [{ disabled: false }];
	const badge = { textContent: "Unread", className: "badge badge-primary", parentElement: { dataset: { read: "read" } } };
	const error = { textContent: "", dataset: { message: "Something went wrong. Try again." } };
	const form = {
		action: "https://example.test/notifications/123",
		matches: (selector) => selector === "form[data-mark-read]",
		closest: () => ({ querySelector: () => badge }),
		querySelector: () => error,
	};
	const root = {
		dataset: rootCursor === undefined ? {} : { notificationCursor: rootCursor },
		addEventListener: (name, listener) => { rootListeners[name] = listener; },
		querySelectorAll: () => buttons,
		querySelector: (selector) => selector === "[data-unread-count]" ? unreadCount :
			selector === "[data-notification-live]" ? liveStatus :
			selector === "[data-notification-cursor]" ? cursorNode : null,
	};
	const fakeWindow = { EventSource: FakeEventSource };
	const fakeDocument = { addEventListener() {} };
	const exportStyle = { module: true, exports: {} };
	new Function("module", "window", "document", "EventSource", "location", "fetch", "FormData", componentsCode)(
		exportStyle, fakeWindow, fakeDocument, FakeEventSource, { href: "https://example.test/notifications", origin: "https://example.test", reload: () => reloads++ },
		request, class { constructor() { return [["csrf", "test-token"]]; } }
	);
	const component = exportStyle.exports.notificationsLive();
	component.$root = root;
	component.init();
	return { listeners, sources, unreadCount, liveStatus, badge, error, buttons, EventSource: FakeEventSource, get closed() { return closed; }, get reloads() { return reloads; }, submit() {
		return rootListeners.submit({ target: form, preventDefault() {} });
	}, fire(name, readyState) {
		if (readyState !== undefined) sources[0].readyState = readyState;
		for (const listener of listeners[name] ?? []) listener();
	} };
}

test("notification stream starts after the cursor on the notification root", () => {
	const state = loadNotifications("root /+");
	assert.equal(state.sources[0].url, "/notifications/events?after=root%20%2F%2B");
	state.fire("error", state.EventSource.CONNECTING);
	state.fire("open", state.EventSource.OPEN);
	state.fire("notification.created");
	assert.equal(state.unreadCount.textContent, "3");
});

test("notification events update live unread feedback and resync reloads", () => {
	const state = loadNotifications();
	assert.equal(state.sources.length, 1);
	assert.equal(state.sources[0].url, "/notifications/events?after=cursor%20%2F%2B");
	state.fire("notification.created");
	assert.equal(state.unreadCount.textContent, "3");
	assert.equal(state.liveStatus.textContent, "New notice. Refresh to see it.");
	state.fire("notification.created");
	assert.equal(state.unreadCount.textContent, "4");

	state.fire("error", state.EventSource.CONNECTING);
	assert.equal(state.liveStatus.textContent, "Reconnecting.");
	state.fire("open", state.EventSource.OPEN);
	assert.equal(state.liveStatus.textContent, "New notice. Refresh to see it.");
	state.fire("notification.created");
	assert.equal(state.unreadCount.textContent, "5");
	assert.equal(state.liveStatus.textContent, "New notice. Refresh to see it.");
	state.fire("resync");
	assert.equal(state.reloads, 1);
	assert.equal(state.closed, false);
});

test("terminal stream errors report unavailable rather than reconnecting", () => {
	const state = loadNotifications();
	state.fire("error", state.EventSource.CLOSED);
	assert.equal(state.liveStatus.textContent, "Live updates unavailable. Refresh to update.");
	assert.equal(state.reloads, 0);
});

test("reconnecting without new notifications clears the connection status", () => {
	const state = loadNotifications();
	state.fire("error", state.EventSource.CONNECTING);
	assert.equal(state.liveStatus.textContent, "Reconnecting.");
	state.fire("open", state.EventSource.OPEN);
	assert.equal(state.liveStatus.textContent, "");
});

test("mark read shows pending state, ignores repeats, then reloads server state", async () => {
	let resolve;
	let requests = 0;
	const state = loadNotifications(undefined, () => {
		requests++;
		return new Promise((done) => { resolve = done; });
	});
	const pending = state.submit();
	assert.equal(state.badge.textContent, "read");
	assert.equal(state.unreadCount.textContent, "1");
	assert.equal(state.buttons[0].disabled, true);
	await state.submit();
	assert.equal(requests, 1);
	resolve({ ok: true, redirected: true, url: "https://example.test/notifications" });
	await pending;
	assert.equal(state.reloads, 1);
});

test("failed or aborted mark read restores state and permits retry", async () => {
	for (const failure of [new Error("offline"), new DOMException("aborted", "AbortError")]) {
		let reject;
		const state = loadNotifications(undefined, () => new Promise((_, fail) => { reject = fail; }));
		const pending = state.submit();
		state.fire("notification.created");
		reject(failure);
		await pending;
		assert.equal(state.badge.textContent, "Unread");
		assert.equal(state.unreadCount.textContent, "3");
		assert.equal(state.buttons[0].disabled, false);
		assert.ok(state.error.textContent);
		assert.equal(state.reloads, 0);
		const retry = state.submit();
		reject(failure);
		await retry;
		assert.equal(state.badge.textContent, "Unread");
	}
});

test("login redirects and HTTP errors do not confirm a mark-read", async () => {
	for (const response of [
		{ ok: true, redirected: true, url: "https://example.test/login" },
		{ ok: false, redirected: false, url: "https://example.test/notifications/123" },
	]) {
		const state = loadNotifications(undefined, async () => response);
		await state.submit();
		assert.equal(state.badge.textContent, "Unread");
		assert.equal(state.unreadCount.textContent, "2");
		assert.equal(state.buttons[0].disabled, false);
		assert.ok(state.error.textContent);
		assert.equal(state.reloads, 0);
	}
});
