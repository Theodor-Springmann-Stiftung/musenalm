let bound = false;

function findTrixPair(button) {
	const toolbar = button.closest("trix-toolbar");
	if (!toolbar) {
		return null;
	}

	const container = toolbar.closest(".trixwrapper") || toolbar.parentElement;
	let editor = null;

	if (toolbar.id) {
		const selector = `trix-editor[toolbar="${CSS.escape(toolbar.id)}"]`;
		editor = container?.querySelector(selector) || document.querySelector(selector);
	}
	if (!editor && container) {
		editor = container.querySelector("trix-editor");
	}
	if (!editor) {
		return null;
	}

	let source = editor.inputElement || null;
	if (!source) {
		const inputId = editor.getAttribute("input");
		if (inputId) {
			source = document.getElementById(inputId);
		}
	}
	if (!source && container) {
		source = container.querySelector("textarea.trix-html-source, textarea");
	}
	if (!source) {
		return null;
	}

	return { toolbar, container, editor, source };
}

function setToolbarButtonsDisabled(toolbar, disabled) {
	const buttons = toolbar.querySelectorAll("button.trix-toolbar-button:not([data-role='trix-html-toggle'])");
	buttons.forEach((btn) => {
		if (disabled) {
			btn.dataset.prevDisabled = btn.disabled ? "true" : "false";
			btn.disabled = true;
		} else {
			if (btn.dataset.prevDisabled === "true") {
				btn.disabled = true;
			} else {
				btn.disabled = false;
			}
			delete btn.dataset.prevDisabled;
		}
	});
}

function closeActiveDialogs(toolbar) {
	toolbar.querySelectorAll("[data-trix-active]").forEach((el) => {
		el.removeAttribute("data-trix-active");
	});
}

function toggleHtmlSourceMode(button) {
	const pair = findTrixPair(button);
	if (!pair) {
		return;
	}

	const { toolbar, container, editor, source } = pair;
	const isHtmlMode = button.getAttribute("aria-pressed") === "true";

	if (!isHtmlMode) {
		closeActiveDialogs(toolbar);
		if (editor.classList.contains("content-editor-annotation-compact")) {
			source.classList.add("content-editor-annotation-compact");
		}
		source.dataset.trixHtmlSnapshot = source.value;
		editor.hidden = true;
		editor.setAttribute("aria-hidden", "true");
		source.hidden = false;
		source.removeAttribute("aria-hidden");
		if (container) {
			container.dataset.trixHtmlMode = "true";
		}

		setToolbarButtonsDisabled(toolbar, true);
		button.classList.add("trix-active");
		button.setAttribute("aria-pressed", "true");
		button.title = "Zum visuellen Editor wechseln";

		source.focus();
		if (typeof source.setSelectionRange === "function") {
			const end = source.value.length;
			source.setSelectionRange(end, end);
		}
		return;
	}

	const html = source.value;
	const changed = source.dataset.trixHtmlSnapshot !== html;
	delete source.dataset.trixHtmlSnapshot;

	source.hidden = true;
	source.setAttribute("aria-hidden", "true");
	editor.hidden = false;
	editor.removeAttribute("aria-hidden");
	if (container) {
		delete container.dataset.trixHtmlMode;
	}

	setToolbarButtonsDisabled(toolbar, false);
	button.classList.remove("trix-active");
	button.setAttribute("aria-pressed", "false");
	button.title = "HTML-Quelltext bearbeiten";

	if (changed && typeof editor.editor?.loadHTML === "function") {
		editor.editor.loadHTML(html);
	}
	editor.focus();
}

export function InitTrixHtmlToggle() {
	if (bound) {
		return;
	}
	bound = true;

	document.addEventListener("click", (event) => {
		const target = event.target instanceof Element ? event.target.closest("[data-role='trix-html-toggle']") : null;
		if (!target) {
			return;
		}
		event.preventDefault();
		toggleHtmlSourceMode(target);
	});
}
