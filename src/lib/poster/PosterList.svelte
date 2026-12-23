<script lang="ts">
	import { onMount } from "svelte";

	interface Props {
		type?: "wrapped" | "vertical";
		children?: import("svelte").Snippet;
	}

	let { type = "wrapped", children }: Props = $props();

	let ulEl: HTMLUListElement | undefined = $state();

	/** Delay between each poster floating in. */
	const STAGGER_MS = 25;
	/** Posters after this many float in together, so none stay blank for long. */
	const MAX_STAGGERED = 40;

	onMount(() => {
		if (!ulEl) return;
		const list = ulEl;
		list.classList.add(type);
		if (type !== "wrapped") return;

		let appeared: Node[] = Array.from(list.children);
		let frame: number | undefined;

		// Posters that appeared together float in one after another. If some are
		// above the screen, we are returning to a scrolled list, so skip the
		// animation (a negative delay starts it already finished).
		function stagger() {
			frame = undefined;
			const posters = Array.from(list.children)
				.filter((el) => appeared.includes(el))
				.map((el) => ({ el, rect: el.getBoundingClientRect() }))
				.filter(({ rect }) => rect.height > 0);
			appeared = [];
			const skip = posters.some(({ rect }) => rect.bottom <= 0);
			posters.forEach(({ el }, i) => {
				const delay = skip ? -1000 : Math.min(i, MAX_STAGGERED) * STAGGER_MS;
				(el as HTMLElement).style.setProperty("--float-delay", `${delay}ms`);
			});
		}

		function scheduleStagger() {
			if (appeared.length <= 0) return;
			// Always queue again, so we run after a scroll position restore that was
			// queued just before these posters appeared, and still before painting.
			if (frame !== undefined) cancelAnimationFrame(frame);
			frame = requestAnimationFrame(stagger);
		}

		const observer = new MutationObserver((records) => {
			for (const { type, target, addedNodes, oldValue } of records) {
				if (type === "childList") {
					if (target === list) appeared.push(...addedNodes);
				} else if (
					// Showing a hidden poster also restarts its animation.
					target.parentNode === list &&
					oldValue?.split(" ").includes("hidden") &&
					!(target as Element).classList.contains("hidden")
				) {
					appeared.push(target);
				}
			}
			scheduleStagger();
		});
		observer.observe(list, {
			childList: true,
			subtree: true,
			attributeFilter: ["class"],
			attributeOldValue: true,
		});
		scheduleStagger();

		return () => {
			observer.disconnect();
			if (frame !== undefined) cancelAnimationFrame(frame);
		};
	});
</script>

<div>
	<ul bind:this={ulEl}>
		{@render children?.()}
	</ul>
</div>

<style lang="scss">
	div {
		display: flex;
		justify-content: center;
	}

	ul {
		display: flex;
		flex-flow: row;
		justify-content: center;
		gap: 10px;
		list-style: none;
		flex-wrap: wrap;
		margin: 20px 10px;
		max-width: 1200px;

		&:global(.vertical) {
			flex-wrap: nowrap;
			justify-content: unset;
			overflow-x: auto;
			padding: 15px 8px;
			margin: 5px 0;
		}

		&:global(.wrapped li) {
			/* `backwards` leaves no animated style behind, so hovered posters
				still show above their neighbours once they have settled. */
			animation: float-in 150ms ease backwards;
			/* Set in script for posters that appear together. */
			animation-delay: var(--float-delay, 0ms);

			@media (prefers-reduced-motion: reduce) {
				animation: none;
			}
		}

		@keyframes float-in {
			from {
				translate: 0 100px;
				opacity: 0;
			}
		}

		&:global(.wrapped li) {
			@media screen and (max-width: 390px) {
				flex: 0 48.5%;
			}
			@media screen and (max-width: 352px) {
				flex: 0 48%;
			}
			@media screen and (width <= 349px) {
				flex: unset;
			}
		}

		&:global(.wrapped .container) {
			min-width: 150px !important;

			@media screen and (width <= 349px), screen and (width > 390px) {
				width: 170px !important;
				min-height: 256.367px !important;
			}
		}
	}
</style>
