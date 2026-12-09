export class SeriesEntryOrder extends HTMLElement {
	constructor() {
		super();
		this._abortController = null;
		this._draggedItem = null;
		this._collator = new Intl.Collator("de");
	}

	connectedCallback() {
		this._abortController?.abort();
		this._abortController = new AbortController();
		const { signal } = this._abortController;

		this._listEl = this.querySelector("[data-role='series-order-list']");
		this._modeInput = this.querySelector("[data-role='series-order-mode-input']");
		this._orderInput = this.querySelector("[data-role='series-order-input']");
		this._modeBadge = this.querySelector("[data-role='series-order-mode-badge']");
		this._hintEl = this.querySelector("[data-role='series-order-hint']");
		this._resetBtn = this.querySelector("[data-role='series-order-reset']");

		if (this._resetBtn) {
			this._resetBtn.addEventListener("click", () => this._restoreOrderByYear(), { signal });
		}

		if (!this._listEl) {
			return;
		}

		this._listEl.addEventListener("click", (event) => {
			const upBtn = event.target.closest("[data-role='series-order-up']");
			if (upBtn) {
				event.preventDefault();
				const item = upBtn.closest("[data-role='series-order-item']");
				this._moveItem(item, -1);
				return;
			}
			const downBtn = event.target.closest("[data-role='series-order-down']");
			if (downBtn) {
				event.preventDefault();
				const item = downBtn.closest("[data-role='series-order-item']");
				this._moveItem(item, 1);
			}
		}, { signal });

		this._listEl.addEventListener("dragstart", (event) => {
			const handle = event.target.closest("[data-role='series-order-drag-handle']");
			if (!handle) {
				event.preventDefault();
				return;
			}
			const item = handle.closest("[data-role='series-order-item']");
			if (!item) {
				return;
			}
			this._draggedItem = item;
			item.classList.add("is-dragging");
			if (event.dataTransfer) {
				event.dataTransfer.effectAllowed = "move";
				event.dataTransfer.setData("text/plain", item.dataset.entryId || "move");
			}
		}, { signal });

		this._listEl.addEventListener("dragover", (event) => {
			if (!this._draggedItem) {
				return;
			}
			event.preventDefault();
			const targetItem = event.target.closest("[data-role='series-order-item']");
			if (!targetItem || targetItem === this._draggedItem) {
				return;
			}
			const rect = targetItem.getBoundingClientRect();
			const insertBefore = event.clientY - rect.top < rect.height / 2;
			if (insertBefore) {
				targetItem.before(this._draggedItem);
			} else {
				targetItem.after(this._draggedItem);
			}
		}, { signal });

		this._listEl.addEventListener("drop", (event) => {
			if (!this._draggedItem) {
				return;
			}
			event.preventDefault();
		}, { signal });

		this._listEl.addEventListener("dragend", () => {
			if (this._draggedItem) {
				this._draggedItem.classList.remove("is-dragging");
			}
			this._draggedItem = null;
			this._commitCustomOrder();
		}, { signal });

		this._refreshRowIndices();
	}

	disconnectedCallback() {
		this._abortController?.abort();
		this._abortController = null;
		this._draggedItem = null;
	}

	_items() {
		if (!this._listEl) {
			return [];
		}
		return Array.from(this._listEl.querySelectorAll(":scope > [data-role='series-order-item']"));
	}

	_moveItem(item, delta) {
		if (!item) {
			return;
		}
		const items = this._items();
		const index = items.indexOf(item);
		if (index < 0) {
			return;
		}
		const targetIndex = index + delta;
		if (targetIndex < 0 || targetIndex >= items.length) {
			return;
		}
		if (delta < 0) {
			items[targetIndex].before(item);
		} else {
			items[targetIndex].after(item);
		}
		this._commitCustomOrder();
	}

	_commitCustomOrder() {
		const ids = this._items()
			.map((item) => (item.dataset.entryId || "").trim())
			.filter(Boolean);
		if (this._modeInput) {
			this._modeInput.value = "custom";
		}
		if (this._orderInput) {
			this._orderInput.value = JSON.stringify(ids);
		}
		this._setModeUI("custom");
		this._refreshRowIndices();
	}

	_restoreOrderByYear() {
		const items = this._items();
		if (items.length === 0 || !this._listEl) {
			return;
		}

		items.sort((a, b) => {
			const yearA = Number.parseInt(a.dataset.year || "0", 10) || 0;
			const yearB = Number.parseInt(b.dataset.year || "0", 10) || 0;
			if (yearA !== yearB) {
				return yearA - yearB;
			}
			const titleA = a.dataset.title || "";
			const titleB = b.dataset.title || "";
			if (titleA !== titleB) {
				const cmp = this._collator.compare(titleA, titleB);
				if (cmp !== 0) {
					return cmp;
				}
			}
			const almA = Number.parseInt(a.dataset.musenalmId || "0", 10) || 0;
			const almB = Number.parseInt(b.dataset.musenalmId || "0", 10) || 0;
			if (almA !== almB) {
				return almA - almB;
			}
			return (a.dataset.entryId || "").localeCompare(b.dataset.entryId || "");
		});

		const fragment = document.createDocumentFragment();
		for (const item of items) {
			fragment.appendChild(item);
		}
		this._listEl.appendChild(fragment);

		if (this._modeInput) {
			this._modeInput.value = "default";
		}
		if (this._orderInput) {
			this._orderInput.value = "[]";
		}
		this._setModeUI("default");
		this._refreshRowIndices();
	}

	_setModeUI(mode) {
		const isCustom = mode === "custom";
		if (this._modeBadge) {
			this._modeBadge.dataset.mode = isCustom ? "custom" : "default";
			this._modeBadge.textContent = isCustom ? "Manuell sortiert" : "Nach Jahr (Standard)";
		}
		if (this._hintEl) {
			this._hintEl.textContent = isCustom
				? "Manuelle Reihenfolge aktiv – zum Übernehmen speichern."
				: "Standard-Sortierung nach Jahr aktiv – zum Übernehmen speichern.";
		}
		if (this._resetBtn) {
			this._resetBtn.disabled = !isCustom;
		}
	}

	_refreshRowIndices() {
		const items = this._items();
		items.forEach((item, index) => {
			const idxEl = item.querySelector("[data-role='series-order-index']");
			if (idxEl) {
				idxEl.textContent = `${index + 1}.`;
			}
			const upBtn = item.querySelector("[data-role='series-order-up']");
			if (upBtn) {
				upBtn.disabled = index === 0;
			}
			const downBtn = item.querySelector("[data-role='series-order-down']");
			if (downBtn) {
				downBtn.disabled = index === items.length - 1;
			}
		});
	}
}
