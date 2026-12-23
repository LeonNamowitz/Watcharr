<script lang="ts">
	import { page } from "$app/state";
	import { store } from "@/store.svelte";
	import Menu, { type MenuConfig } from "@/lib/Menu.svelte";

	interface Props {
		conf?: MenuConfig;
		anchor?: HTMLElement;
	}

	let { conf, anchor }: Props = $props();

	let isPublicListSearch = $derived(
		page.url.pathname.startsWith("/lists/") &&
			!!page.url.searchParams.get("query")?.trim(),
	);

	function sortClicked(type: string) {
		window.scrollTo({ top: 0 });
		let mode = "DOWN";
		// If this sort is already the `activeSort`
		if (store.activeSort[0] == type) {
			if (store.activeSort[1] === "DOWN") {
				mode = "UP";
			} else if (store.activeSort[1] === "UP") {
				mode = "";
			}
		}
		if (!mode) {
			// If there is no mode, then we are turning this
			// sort off, so reset the activeSort array.
			store.activeSort = [];
			return;
		}
		store.activeSort = [type, mode];
	}

	function getDirectionClass(sort: string): string {
		if (store.activeSort[0] !== sort) {
			return "";
		}
		if (store.activeSort[1]) {
			return store.activeSort[1].toLowerCase();
		}
		return "";
	}
</script>

<Menu
	{anchor}
	conf={conf ?? {
		width: "180px",
		right: "90px",
		arrowLeft: isPublicListSearch ? "61px" : "21px",
	}}
>
	<button
		class={`plain ${getDirectionClass("DATEADDED")}`}
		onclick={() => sortClicked("DATEADDED")}
	>
		Date Added
	</button>
	<button
		class={`plain ${getDirectionClass("LASTCHANGED")}`}
		onclick={() => sortClicked("LASTCHANGED")}
	>
		Last Changed
	</button>
	<button
		class={`plain ${getDirectionClass("LASTFIN")}`}
		onclick={() => sortClicked("LASTFIN")}
	>
		Last Finished
	</button>
	<button
		class={`plain ${getDirectionClass("RATING")}`}
		onclick={() => sortClicked("RATING")}
	>
		Rating
	</button>
	<button
		class={`plain ${getDirectionClass("PLAYTIME")}`}
		onclick={() => sortClicked("PLAYTIME")}
	>
		Playtime
	</button>
	<button
		class={`plain ${getDirectionClass("ALPHA")}`}
		onclick={() => sortClicked("ALPHA")}
	>
		Alphabetical
	</button>
	<button
		class={`plain ${getDirectionClass("DATERELEASED")}`}
		onclick={() => sortClicked("DATERELEASED")}
	>
		Release Date
	</button>
</Menu>

<style lang="scss">
	button {
		position: relative;

		&.down::before {
			content: "\2193";
		}

		&.up::before {
			content: "\2191";
		}

		&.on::before {
			content: "\2713";
		}

		&::before {
			position: absolute;
			top: 4px;
			left: 12px;
			font-family:
				system-ui,
				-apple-system,
				BlinkMacSystemFont;
			font-size: 18px;
		}
	}
</style>
