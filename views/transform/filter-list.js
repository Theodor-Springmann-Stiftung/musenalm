const FILTER_LIST_LIST = "filter-list-list";
const FILTER_LIST_ITEM = "filter-list-item";
const FILTER_LIST_INPUT = "filter-list-input";
const FILTER_LIST_SEARCHABLE = "filter-list-searchable";
const INITIAL_RENDER_BATCH = 150;
const SCROLL_RENDER_BATCH = 150;
const INPUT_DEBOUNCE_MS = 80;

export class FilterList extends HTMLElement {
	#hiddenlist = false;
	#renderScheduled = false;
	#renderedCount = 0;
	#filteredItems = [];
	#inputTimer = null;
	#visibilityObserver = null;
	#initialized = false;

	constructor() {
		super();
		this._items = [];
		this._url = "";
		this._htmxUrl = "";
		this._htmxTarget = "";
		this._filterstart = false;
		this._placeholder = "Liste filtern...";
		this._queryparam = "";
		this._activeparam = "";
		this._filter = "";
		this._boundOnInput = this.onInput.bind(this);
		this._boundOnEnter = this.onEnter.bind(this);
		this._boundOnGainFocus = this.onGainFocus.bind(this);
		this._boundOnLoseFocus = this.onLoseFocus.bind(this);
		this._boundOnListScroll = this.onListScroll.bind(this);
		this._boundOnClick = this.onClick.bind(this);
		this._boundSyncActive = this.syncActiveState.bind(this);
	}

	static get observedAttributes() {
		return ["data-url", "data-htmx-url", "data-htmx-target", "data-filterstart", "data-placeholder", "data-queryparam", "data-active-param"];
	}

	set items(data) {
		if (Array.isArray(data)) {
			this._items = data;
			this._scheduleRender();
		}
	}

	get items() {
		return this._items;
	}

	connectedCallback() {
		this._url = this.getAttribute("data-url") || "./";
		this._htmxUrl = this.getAttribute("data-htmx-url") || "";
		this._htmxTarget = this.getAttribute("data-htmx-target") || "";
		this._filterstart = this.getAttribute("data-filterstart") === "true";
		this._placeholder = this.getAttribute("data-placeholder") || "Liste filtern...";
		this._queryparam = this.getAttribute("data-queryparam") || "";
		this._activeparam = this.getAttribute("data-active-param") || this._queryparam;

		if (this._filterstart) {
			this.#hiddenlist = true;
		}

		if (!this.#initialized) {
			this.#initialized = true;
			this.addEventListener("input", this._boundOnInput);
			this.addEventListener("keydown", this._boundOnEnter);
			this.addEventListener("focusin", this._boundOnGainFocus);
			this.addEventListener("focusout", this._boundOnLoseFocus);
			this.addEventListener("click", this._boundOnClick);
		}

		document.addEventListener("htmx:afterSettle", this._boundSyncActive);
		window.addEventListener("popstate", this._boundSyncActive);

		this._scheduleRender();
	}

	disconnectedCallback() {
		if (this.#inputTimer) {
			clearTimeout(this.#inputTimer);
			this.#inputTimer = null;
		}
		if (this.#visibilityObserver) {
			this.#visibilityObserver.disconnect();
			this.#visibilityObserver = null;
		}
		document.removeEventListener("htmx:afterSettle", this._boundSyncActive);
		window.removeEventListener("popstate", this._boundSyncActive);
	}

	attributeChangedCallback(name, oldValue, newValue) {
		if (oldValue === newValue) {
			return;
		}
		if (name === "data-url") {
			this._url = newValue || "./";
		} else if (name === "data-htmx-url") {
			this._htmxUrl = newValue || "";
		} else if (name === "data-htmx-target") {
			this._htmxTarget = newValue || "";
		} else if (name === "data-filterstart") {
			this._filterstart = newValue === "true";
		} else if (name === "data-placeholder") {
			this._placeholder = newValue || "Liste filtern...";
		} else if (name === "data-queryparam") {
			this._queryparam = newValue || "";
			if (!this.getAttribute("data-active-param")) {
				this._activeparam = this._queryparam;
			}
		} else if (name === "data-active-param") {
			this._activeparam = newValue || this._queryparam;
		}
		this._scheduleRender();
	}

	_scheduleRender() {
		if (this.#renderScheduled) {
			return;
		}
		this.#renderScheduled = true;
		queueMicrotask(() => {
			this.#renderScheduled = false;
			if (!this.isConnected) {
				return;
			}
			this.render();
		});
	}

	_isHiddenByLayout() {
		// On mobile (< lg), #reihenfilter is display:none; skip building DOM until visible.
		return this.offsetParent === null && getComputedStyle(this).position !== "fixed";
	}

	_ensureVisibilityObserver() {
		if (this.#visibilityObserver || typeof ResizeObserver !== "function") {
			return;
		}
		this.#visibilityObserver = new ResizeObserver(() => {
			if (!this._isHiddenByLayout()) {
				this.#visibilityObserver?.disconnect();
				this.#visibilityObserver = null;
				this.render();
			}
		});
		this.#visibilityObserver.observe(this);
	}

	onClick(e) {
		if (!this._htmxTarget) {
			return;
		}
		const link = e.target instanceof Element ? e.target.closest("a." + FILTER_LIST_ITEM) : null;
		if (link) {
			window.dispatchEvent(new CustomEvent("reihen-nav"));
		}
	}

	onInput(e) {
		if (e.target && e.target.tagName.toLowerCase() === "input") {
			const nextFilter = e.target.value;
			if (this.#inputTimer) {
				clearTimeout(this.#inputTimer);
			}
			this.#inputTimer = setTimeout(() => {
				this.#inputTimer = null;
				this._filter = nextFilter;
				this.renderList();
			}, INPUT_DEBOUNCE_MS);
		}
	}

	onGainFocus(e) {
		if (e.target && e.target.tagName.toLowerCase() === "input") {
			this.#hiddenlist = false;
			this.renderList();
		}
	}

	onLoseFocus(e) {
		const input = this.querySelector("input");
		if (e.target && e.target === input) {
			const relatedElement = e.relatedTarget;
			if (relatedElement && this.contains(relatedElement)) {
				return;
			}

			input.value = "";
			this._filter = "";
			if (this._filterstart) {
				this.#hiddenlist = true;
			}
			this.renderList();
		}
	}

	onEnter(e) {
		if (e.target && e.target.tagName.toLowerCase() === "input" && e.key === "Enter") {
			e.preventDefault();
			const link = this.querySelector("a");
			if (link) {
				link.click();
			}
		}
	}

	onListScroll(e) {
		const list = e.currentTarget;
		if (!list || this.#renderedCount >= this.#filteredItems.length) {
			return;
		}
		if (list.scrollTop + list.clientHeight >= list.scrollHeight - 160) {
			this._appendMoreItems(list);
		}
	}

	mark() {
		if (!this._filter || typeof Mark !== "function") {
			return;
		}

		const list = this.querySelector("." + FILTER_LIST_LIST);
		if (!list) {
			return;
		}

		const instance = new Mark(list.querySelectorAll("." + FILTER_LIST_SEARCHABLE));
		instance.mark(this._filter, {
			separateWordSearch: true,
		});
	}

	setHREFFunc(fn) {
		this.getHREF = fn;
		this._scheduleRender();
	}

	setLinkTextFunc(fn) {
		this.getLinkText = fn;
		this._scheduleRender();
	}

	setSearchTextFunc(fn) {
		this.getSearchText = fn;
		this._scheduleRender();
	}

	getHREF(item) {
		if (!item || item.id == null) {
			return "";
		}
		return String(item.id);
	}

	getHREFEncoded(item) {
		return encodeURIComponent(this.getHREF(item));
	}

	getSearchText(item) {
		if (!item || !item.name) {
			return "";
		}
		return String(item.name);
	}

	#activeContext() {
		const params = new URLSearchParams(window.location.search);
		return {
			activeQuery: this._activeparam ? params.get(this._activeparam) || "" : "",
			href: window.location.href,
			baseUrl: this._queryparam ? new URL(window.location.href) : null,
		};
	}

	#isActiveWithContext(item, ctx) {
		if (!item) {
			return false;
		}

		const href = this.getHREF(item);
		if (href === "") {
			return false;
		}

		if (this._activeparam) {
			return ctx.activeQuery === href;
		}

		return ctx.href.endsWith(href);
	}

	getLinkText(item) {
		const text = this.getSearchText(item);
		if (text === "") {
			return "";
		}
		return `<span class="${FILTER_LIST_SEARCHABLE}">${text}</span>`;
	}

	getURL(item, ctx) {
		if (this._queryparam) {
			const url = new URL(ctx && ctx.baseUrl ? ctx.baseUrl.href : window.location.href);
			const params = new URLSearchParams(url.search);
			params.set(this._queryparam, this.getHREF(item));
			params.delete("page");
			url.search = params.toString();
			return url.toString();
		}
		return this._url + this.getHREFEncoded(item);
	}

	_buildItemHTML(item, index, ctx) {
		const url = this.getURL(item, ctx);
		const isActive = this.#isActiveWithContext(item, ctx);
		const itemKey = this.getHREF(item);
		let hxAttrs;
		if (this._htmxUrl && this._htmxTarget) {
			const htmxUrl = this._htmxUrl + this.getHREFEncoded(item);
			hxAttrs = `hx-get="${htmxUrl}" hx-push-url="${url}" hx-target="${this._htmxTarget}" hx-swap="outerHTML show:none" hx-indicator="body"`;
		} else {
			hxAttrs = `hx-indicator="body" hx-swap="outerHTML show:none" hx-select="main" hx-target="main"`;
		}
		return `
			<a
				href="${url}"
				data-item-key="${itemKey}"
				${hxAttrs}
				class="${FILTER_LIST_ITEM} block px-2.5 py-0.5 hover:bg-slate-200 no-underline ${index % 2 === 0 ? "bg-stone-100" : "bg-stone-50"}"
				${isActive ? 'aria-current="page"' : ""}>
				${this.getLinkText(item)}
			</a>
		`;
	}

	_computeFilteredItems() {
		if (!this._filter) {
			return this._items;
		}
		const filterLower = this._filter.toLowerCase();
		if (!this._filterstart) {
			const tokens = filterLower.split(" ").filter(Boolean);
			if (tokens.length === 0) {
				return this._items;
			}
			return this._items.filter((item) => {
				const haystack = this.getSearchText(item).toLowerCase();
				return tokens.every((token) => haystack.includes(token));
			});
		}
		return this._items.filter((item) => {
			return this.getSearchText(item).toLowerCase().startsWith(filterLower);
		});
	}

	_appendMoreItems(list) {
		const ctx = this.#activeContext();
		const nextEnd = Math.min(this.#renderedCount + SCROLL_RENDER_BATCH, this.#filteredItems.length);
		if (nextEnd <= this.#renderedCount) {
			return;
		}
		const chunks = [];
		for (let i = this.#renderedCount; i < nextEnd; i++) {
			chunks.push(this._buildItemHTML(this.#filteredItems[i], i, ctx));
		}
		this.#renderedCount = nextEnd;

		const wrapper = document.createElement("div");
		wrapper.innerHTML = chunks.join("");
		const frag = document.createDocumentFragment();
		const added = [];
		while (wrapper.firstElementChild) {
			const child = wrapper.firstElementChild;
			added.push(child);
			frag.appendChild(child);
		}
		list.appendChild(frag);
		if (typeof htmx !== "undefined" && htmx) {
			for (const el of added) {
				htmx.process(el);
			}
		}
	}

	syncActiveState() {
		const list = this.querySelector("." + FILTER_LIST_LIST);
		if (!list) {
			return;
		}
		const ctx = this.#activeContext();
		const links = list.querySelectorAll("a." + FILTER_LIST_ITEM);
		for (const link of links) {
			const key = link.getAttribute("data-item-key") || "";
			const active = this._activeparam ? key !== "" && ctx.activeQuery === key : key !== "" && ctx.href.endsWith(key);
			if (active) {
				link.setAttribute("aria-current", "page");
			} else {
				link.removeAttribute("aria-current");
			}
		}
	}

	renderList() {
		const list = this.querySelector("." + FILTER_LIST_LIST);
		if (!list) {
			return;
		}
		list.classList.toggle("hidden", this.#hiddenlist);
		if (this.#hiddenlist) {
			return;
		}

		this.#filteredItems = this._computeFilteredItems();
		const ctx = this.#activeContext();
		const limit = Math.min(INITIAL_RENDER_BATCH, this.#filteredItems.length);
		const chunks = [];
		for (let i = 0; i < limit; i++) {
			chunks.push(this._buildItemHTML(this.#filteredItems[i], i, ctx));
		}
		this.#renderedCount = limit;
		list.innerHTML = chunks.length > 0 ? chunks.join("") : this.NoItems(this.#filteredItems);
		list.scrollTop = 0;

		if (typeof htmx !== "undefined" && htmx) {
			htmx.process(list);
		}
		this.mark();
	}

	render() {
		if (this._isHiddenByLayout()) {
			this._ensureVisibilityObserver();
			return;
		}

		this.innerHTML = `
            <div class="font-serif text-base shadow-inner border border-stone-100">
				${this.Input()}
				<div class="${FILTER_LIST_LIST} pt-1 max-h-60 overflow-auto bg-stone-50 ${this.#hiddenlist ? "hidden" : ""}"></div>
            </div>
        `;
		const list = this.querySelector("." + FILTER_LIST_LIST);
		if (list) {
			list.addEventListener("scroll", this._boundOnListScroll, { passive: true });
		}
		this.renderList();
	}

	NoItems(items) {
		if (items.length === 0) {
			return `<div class="px-2 py-0.5 italic text-gray-500">Keine Einträge gefunden</div>`;
		}
		return "";
	}

	Input() {
		return `
			<div class="flex w-full py-0.5 border-b border-zinc-600 bg-stone-50">
				<i class="ri-arrow-right-s-line pl-2"></i>
				<div class="grow">
					<input
						type="text"
						placeholder="${this._placeholder}"
						class="${FILTER_LIST_INPUT} w-full placeholder:italic px-2 py-0.5" />
				</div>
			</div>
		`;
	}
}
