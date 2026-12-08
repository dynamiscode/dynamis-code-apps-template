(() => {
	const warming = new Set();
	const lastWarmed = new WeakMap();
	const warm = (event) => {
		const link = event.target.closest?.("a[data-dashboard-page]");
		if (!link || link.origin !== location.origin || warming.has(link.href)) return;
		if (event.type === "mouseover" && link.contains(event.relatedTarget)) return;
		if (Date.now() - (lastWarmed.get(link) ?? 0) < 5000) return;
		const url = link.href;
		lastWarmed.set(link, Date.now());
		fetch(url, {
			credentials: "same-origin",
			mode: "same-origin",
			redirect: "error",
			cache: "no-cache",
			priority: "low",
			headers: { "X-Dashboard-Fragment": "1" },
		}).then((response) => {
			if (!response.ok) lastWarmed.delete(link);
		}).catch(() => lastWarmed.delete(link)).finally(() => warming.delete(url));
	};
	document.addEventListener("mouseover", warm, { passive: true });
	document.addEventListener("focusin", warm, { passive: true });
	document.addEventListener("touchstart", warm, { passive: true });

	const source = (event) => {
		const element = event.detail?.ctx?.sourceElement;
		return element?.matches?.("a[data-dashboard-page]") ? element : null;
	};

	document.addEventListener("htmx:before:response", (event) => {
		const link = source(event);
		const response = event.detail?.ctx?.response;
		if (!link || !response) return;
		const type = response.headers?.get("Content-Type")?.trim() ?? "";
		if (response.status !== 200 || response.raw?.redirected || response.headers?.get("Content-Disposition") != null || !/^text\/html(?:[ \t]*;[ \t]*charset[ \t]*=[ \t]*(?:utf-8|"utf-8"))?$/i.test(type)) {
			event.preventDefault();
			window.location.assign(link.href);
		}
	});

	document.addEventListener("htmx:error", (event) => {
		const link = source(event);
		if (link && !event.detail?.ctx?.response) window.location.assign(link.href);
	});

	document.addEventListener("htmx:after:settle", (event) => {
		if (!event.detail?.task?.sourceElement?.matches?.("a[data-dashboard-page]")) return;
		const heading = event.target.querySelector("h1");
		if (heading) {
			heading.tabIndex = -1;
			heading.focus();
		}
	});
})();
