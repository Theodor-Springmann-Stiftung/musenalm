import { delegate } from "tippy.js";

/**
 * Tippy v6 natively reads the `data-tippy-content` attribute as tooltip content,
 * and any other `data-tippy-*` attribute as a per-element prop override (e.g.
 * `data-tippy-placement="top"`).
 *
 * We use a single delegated Tippy instance on document.body instead of eagerly
 * instantiating hundreds/thousands of Tippy objects per page load or HTMX swap.
 */
const TIPPY_SELECTOR = "[data-tippy-content]";
let delegatedTooltips = null;

export function initStatusTooltips() {
	if (delegatedTooltips || !document.body) {
		return;
	}

	delegatedTooltips = delegate(document.body, {
		target: TIPPY_SELECTOR,
		// Default placement; overridden per element via data-tippy-placement
		placement: "right",
		arrow: true,
		// Short delay so it doesn't flash on quick mouse-overs;
		// hides quickly so it doesn't block interactions
		delay: [400, 100],
		duration: [150, 100],
	});
}
