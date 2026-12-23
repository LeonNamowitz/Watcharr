import type { Attachment } from "svelte/attachments";

/**
 * Calls `cb` when the user clicks outside of the element or presses Escape.
 *
 * Only attach it while there is something to dismiss, so the events are not
 * registered all the time.
 */
export default function dismissable(cb: () => void): Attachment<HTMLElement> {
	return (node) => {
		// `pointerup` because iOS doesn't send clicks for plain page content. A
		// touch that turns into a scroll doesn't trigger it.
		const onPointerUp = (e: PointerEvent) => {
			// The empty space of the element itself counts as outside.
			if (e.target === node || !node.contains(e.target as Node)) cb();
		};
		const onKeydown = (e: KeyboardEvent) => {
			if (e.key === "Escape") cb();
		};

		document.addEventListener("pointerup", onPointerUp, true);
		document.addEventListener("keydown", onKeydown);

		return () => {
			document.removeEventListener("pointerup", onPointerUp, true);
			document.removeEventListener("keydown", onKeydown);
		};
	};
}
