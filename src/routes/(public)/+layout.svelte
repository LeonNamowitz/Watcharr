<script lang="ts">
	import { afterNavigate, goto } from "$app/navigation";
	import { resolve } from "$app/paths";
	import { page } from "$app/state";
	import Icon from "@/lib/Icon.svelte";
	import tooltip from "@/lib/actions/tooltip";
	import DetailedMenu from "@/lib/nav/DetailedMenu.svelte";
	import FilterMenu from "@/lib/watched/refine/FilterMenu.svelte";
	import NavShell from "@/lib/nav/NavShell.svelte";
	import SortMenu from "@/lib/watched/refine/SortMenu.svelte";
	import {
		hasPeopleSearch,
		parseSearchTypes,
		setSearchTypesOnUrl,
		type SelectableSearchType,
	} from "@/lib/search/searchTypes";
	import { optionalAuthReq } from "@/lib/util/api";
	import { ReqerError } from "@/lib/util/fetch";
	import { isTouch } from "@/lib/util/helpers";
	import { publicListHistoryState } from "@/lib/util/listNavigation.svelte";
	import WatchedListMediaToggle from "@/lib/watched/WatchedListMediaToggle.svelte";
	import {
		applyWatchedListState,
		beginTemporaryWatchedListState,
		captureWatchedListState,
		defaultSort,
		defaultWLDetailedView,
		setWatchedListPreset,
		store,
		type WatchedListStateSnapshot,
	} from "@/store.svelte";
	import type { Follow, PrivateUser } from "@/types";
	import { onMount, setContext, untrack } from "svelte";
	import StatsBackgroundToggle from "@/lib/stats/StatsBackgroundToggle.svelte";
	import {
		STATS_BACKGROUND_CONTEXT,
		type StatsBackgroundState,
	} from "@/lib/stats/backgroundContext";

	interface Props {
		children?: import("svelte").Snippet;
	}

	let { children }: Props = $props();
	const statsBackground = $state<StatsBackgroundState>({ enabled: true });
	setContext(STATS_BACKGROUND_CONTEXT, statsBackground);
	const restoreWatchedListState = beginTemporaryWatchedListState();
	let mainListState: WatchedListStateSnapshot;
	let activeListState: "main" | "search" | undefined;
	let activeSearchQuery = "";
	let listStatesReady = $state(false);

	let navEl: HTMLElement | undefined = $state();
	let mainSearchEl: HTMLInputElement | undefined = $state();
	let detailedButtonEl: HTMLButtonElement | undefined = $state();
	let sortButtonEl: HTMLButtonElement | undefined = $state();
	let filterButtonEl: HTMLButtonElement | undefined = $state();
	let searchTimeout: number;
	let scroll = 0;
	let isAuthenticated = $derived(Boolean(store.userInfo));
	let isStatsPage = $derived(
		page.route?.id === "/(public)/lists/[id]/[username]/stats",
	);
	let detailedMenuShown = $state(false);
	let sortMenuShown = $state(false);
	let filterMenuShown = $state(false);
	let isListPage = $derived(
		/^\/lists\/[^/]+\/[^/]+\/?$/.test(page.url.pathname),
	);
	let isSearchActive = $derived(
		isListPage && Boolean(page.url.searchParams.get("query")?.trim()),
	);
	let searchTypes = $derived(
		parseSearchTypes(page.url.searchParams.get("type")),
	);
	let isPersonSearch = $derived(hasPeopleSearch(searchTypes));
	let isGlobalSearch = $derived(
		isSearchActive &&
			(page.url.searchParams.get("scope") === "all" || isPersonSearch),
	);
	let isPersonPage = $derived(
		/^\/lists\/[^/]+\/[^/]+\/person\/[^/]+\/?$/.test(page.url.pathname),
	);
	let homeHref = $derived(
		`/lists/${page.params.id}/${page.params.username}` as `/lists/${string}/${string}`,
	);

	function defaultSearchState(): WatchedListStateSnapshot {
		return {
			sort: ["LASTFIN", "DOWN"],
			filters: {
				type: [],
				status: ["planned", "watching", "finished", "hold", "dropped"],
				meta: {},
			},
			preset: undefined,
			detailedView: [...defaultWLDetailedView],
		};
	}

	$effect(() => {
		if (!listStatesReady || !isListPage) return;
		const query = page.url.searchParams.get("query")?.trim() ?? "";
		const nextState = isSearchActive ? "search" : "main";
		if (
			nextState === activeListState &&
			(nextState === "main" || query === activeSearchQuery)
		) {
			return;
		}

		untrack(() => {
			if (activeListState === "main") {
				mainListState = captureWatchedListState();
			}
			applyWatchedListState(
				nextState === "main" ? mainListState : defaultSearchState(),
			);
			activeListState = nextState;
			activeSearchQuery = nextState === "search" ? query : "";
		});
	});

	function closeMenus(except?: "detailed" | "sort" | "filter") {
		if (except !== "detailed") detailedMenuShown = false;
		if (except !== "sort") sortMenuShown = false;
		if (except !== "filter") filterMenuShown = false;
	}

	function toggleListMenu(menu: "sort" | "filter") {
		const wasShown = menu === "sort" ? sortMenuShown : filterMenuShown;
		closeMenus();
		if (wasShown) return;

		if (menu === "sort") {
			sortMenuShown = true;
		} else {
			filterMenuShown = true;
		}
	}

	function setActiveSearchTypes(types: SelectableSearchType[]) {
		const location = new URL(page.url);
		setSearchTypesOnUrl(location, types);
		const searchParams = location.searchParams.toString();
		goto(
			resolve(
				`/lists/${page.params.id}/${page.params.username}${searchParams ? `?${searchParams}` : ""}`,
			),
			{
				state: publicListHistoryState(location, page.url, page.state),
			},
		);
	}

	function handleSearch(ev: Event) {
		if (ev instanceof InputEvent && ev.isComposing) return;
		const target = ev.currentTarget as HTMLInputElement;
		clearTimeout(searchTimeout);
		searchTimeout = window.setTimeout(
			() => {
				// Keep the query as typed: trimming here removes the trailing
				// space needed when the user is starting the next word.
				const query = target.value;
				const location = new URL(page.url);
				location.searchParams.delete("listDepth");
				if (query.trim()) {
					location.searchParams.set("query", query);
				} else {
					location.searchParams.delete("query");
					location.searchParams.delete("scope");
					location.searchParams.delete("type");
				}
				let searchParams = location.searchParams.toString();
				let listLocation = searchParams
					? resolve(
							`/lists/${page.params.id}/${page.params.username}?${searchParams}`,
						)
					: resolve(`/lists/${page.params.id}/${page.params.username}`);
				if (listLocation === `${page.url.pathname}${page.url.search}`) return;

				const restoreFocus = document.activeElement === target;
				if (restoreFocus) target.autofocus = true;
				goto(listLocation, {
					state: publicListHistoryState(location, page.url, page.state),
				}).then(() => {
					if (!restoreFocus || document.activeElement !== target) {
						target.autofocus = false;
						return;
					}
					if (!document.body.classList.contains("split-nav")) {
						mainSearchEl?.focus();
						if (mainSearchEl) mainSearchEl.autofocus = false;
					} else {
						target.focus();
					}
					target.autofocus = false;
				});
			},
			isTouch() ? (target.value.trim() ? 800 : 1600) : 500,
		);
	}

	function decideOnNavSplit() {
		// Detail pages only have the logo and login/profile action in the top
		// row, so keep their search inline even on mobile.
		if (!isListPage) {
			document.body.classList.remove("split-nav");
			return;
		}
		// Give the search its own row on narrow list pages so the logo and
		// list controls remain comfortably usable, including at high zoom levels.
		if (window.innerWidth <= 520) {
			document.body.classList.add("split-nav");
			return;
		}
		const bigInput = navEl?.querySelector("input:not(.small)");
		if (!bigInput) return;
		if (bigInput.getBoundingClientRect().width <= 45) {
			document.body.classList.add("split-nav");
		} else {
			document.body.classList.remove("split-nav");
		}
	}

	function docOnScroll() {
		if (scroll > window.scrollY) {
			navEl?.classList.remove("scrolled-down");
			document.body.classList.add("nav-shown");
		} else {
			navEl?.classList.add("scrolled-down");
			document.body.classList.remove("nav-shown");
			closeMenus();
		}
		scroll = window.scrollY;
	}

	function handleGlobalKeybind(ev: KeyboardEvent) {
		if (ev.key.toLowerCase() === "s" && ev.ctrlKey) {
			ev.preventDefault();
			mainSearchEl?.focus();
		}
	}

	async function restoreSignedInViewer() {
		const [userResult, followsResult] = await Promise.allSettled([
			optionalAuthReq.get<PrivateUser>("/user"),
			optionalAuthReq.get<Follow[]>("/follow"),
		]);

		if (userResult.status === "fulfilled") {
			store.userInfo = userResult.value;
		} else {
			console.warn(
				"Public layout could not restore signed-in viewer",
				userResult.reason,
			);
			if (
				ReqerError.isReqerError(userResult.reason) &&
				userResult.reason.response?.status === 401
			) {
				localStorage.removeItem("token");
			}
			store.userInfo = undefined;
		}

		if (followsResult.status === "fulfilled") {
			store.follows = followsResult.value;
		} else {
			console.warn(
				"Public layout could not load follows",
				followsResult.reason,
			);
			store.follows = [];
		}
	}

	onMount(() => {
		setWatchedListPreset("recentlyWatched", false);
		mainListState = captureWatchedListState();
		activeListState = "main";
		if (isListPage && isSearchActive) {
			applyWatchedListState(defaultSearchState());
			activeListState = "search";
			activeSearchQuery = page.url.searchParams.get("query")?.trim() ?? "";
		}
		listStatesReady = true;

		const token = localStorage.getItem("token");
		if (token) {
			restoreSignedInViewer();
		}

		scroll = window.scrollY;
		decideOnNavSplit();
		window.addEventListener("resize", decideOnNavSplit);
		window.document.addEventListener("scroll", docOnScroll);
		window.document.addEventListener("keydown", handleGlobalKeybind);

		return () => {
			restoreWatchedListState();
			clearTimeout(searchTimeout);
			window.removeEventListener("resize", decideOnNavSplit);
			window.document.removeEventListener("scroll", docOnScroll);
			window.document.removeEventListener("keydown", handleGlobalKeybind);
			document.body.classList.remove("split-nav", "nav-shown");
		};
	});

	afterNavigate(() => {
		decideOnNavSplit();
		closeMenus();
	});

	const publicMenuPosition = {
		top: "38px",
		left: "0",
		viewportPadding: 40,
	};
</script>

{#snippet navActions()}
	{#if isListPage && !isSearchActive}
		<WatchedListMediaToggle showGames={true} placement="nav" />
	{/if}
	{#if isListPage || isPersonPage}
		<div class="control">
			<button
				bind:this={detailedButtonEl}
				class="plain other detailedView"
				onclick={() => {
					closeMenus("detailed");
					detailedMenuShown = !detailedMenuShown;
				}}
				use:tooltip={{
					text: "Detailed View",
					pos: "bot",
					condition: !detailedMenuShown,
				}}
			>
				<Icon i="eye" />
			</button>
			{#if detailedMenuShown}
				<DetailedMenu
					anchor={detailedButtonEl}
					conf={{
						width: "200px",
						...publicMenuPosition,
					}}
				/>
			{/if}
		</div>
	{/if}
	{#if isListPage && !isGlobalSearch}
		<div class="control">
			<button
				bind:this={sortButtonEl}
				class="plain other sort"
				onclick={() => toggleListMenu("sort")}
				use:tooltip={{
					text: "Sort",
					pos: "bot",
					condition: !sortMenuShown,
				}}
			>
				<Icon i="sort" />
				{#if store.activeSort?.length === 2 && store.activeSort[1] && JSON.stringify(store.activeSort) !== JSON.stringify(defaultSort)}
					<span class="indicator"></span>
				{/if}
			</button>
			{#if sortMenuShown}
				<SortMenu
					anchor={sortButtonEl}
					conf={{
						width: "180px",
						...publicMenuPosition,
					}}
				/>
			{/if}
		</div>
		<div class="control">
			<button
				bind:this={filterButtonEl}
				class="plain other filter"
				onclick={() => toggleListMenu("filter")}
				use:tooltip={{
					text: "Filter",
					pos: "bot",
					condition: !filterMenuShown,
				}}
			>
				<Icon i="filter" />
				{#if store.hasActiveFilters || (isSearchActive && searchTypes.length > 0)}
					<span class="indicator"></span>
				{/if}
			</button>
			{#if filterMenuShown}
				<FilterMenu
					anchor={filterButtonEl}
					showGames={true}
					showTypes={true}
					showThoughts={false}
					searchTypes={isSearchActive ? searchTypes : undefined}
					onSearchTypesChange={isSearchActive
						? setActiveSearchTypes
						: undefined}
					conf={{
						width: "200px",
						...publicMenuPosition,
					}}
				/>
			{/if}
		</div>
	{/if}
	{#if isStatsPage}<StatsBackgroundToggle />{/if}
	<a
		class="plain-btn other session"
		href={resolve(isAuthenticated ? "/" : "/login")}
		use:tooltip={{
			text: isAuthenticated ? "My List" : "Log In",
			pos: "bot",
		}}
	>
		<Icon i="person" wh={24} />
	</a>
{/snippet}

<NavShell
	bind:navEl
	bind:mainSearchEl
	{homeHref}
	searchPlaceholder="Search this list"
	bind:searchValue={store.searchQuery}
	onSearch={handleSearch}
	actions={navActions}
	onDismissMenu={detailedMenuShown || sortMenuShown || filterMenuShown
		? closeMenus
		: undefined}
	variant="public"
/>

{@render children?.()}
