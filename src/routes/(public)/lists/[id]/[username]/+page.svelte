<script lang="ts">
	import Icon from "@/lib/Icon.svelte";
	import Spinner from "@/lib/Spinner.svelte";
	import tooltip from "@/lib/actions/tooltip.js";
	import UserAvatar from "@/lib/img/UserAvatar.svelte";
	import { followUser, noAuthReq, unfollowUser } from "@/lib/util/api.js";
	import {
		applyWatchedListState,
		clearActiveFilters,
		defaultWLDetailedView,
		store,
		type WatchedListStateSnapshot,
	} from "@/store.svelte.js";
	import {
		MediaTypeE,
		SearchType,
		type Media,
		type PaginationResponse,
		type PublicUser,
		type SearchResponseMeta,
	} from "@/types.js";
	import { onDestroy, untrack } from "svelte";
	import paginatedLoader from "@/lib/util/paginatedLoader.svelte.js";
	import infScroll from "@/lib/util/infScroll.js";
	import {
		backToPublicList,
		createListSnapshot,
		publicListDetailDepth,
		publicListHistoryState,
		type PublicListNavigation,
	} from "@/lib/util/listNavigation.svelte";
	import { page } from "$app/state";
	import PosterList from "@/lib/poster/PosterList.svelte";
	import Poster from "@/lib/poster/Poster.svelte";
	import WatchedListCount from "@/lib/watched/WatchedListCount.svelte";
	import WatchedListShortcuts from "@/lib/watched/WatchedListShortcuts.svelte";
	import Error from "@/lib/Error.svelte";
	import { goto } from "$app/navigation";
	import { resolve } from "$app/paths";
	import { parseTokenPayload } from "@/lib/util/helpers";
	import SearchControls from "@/lib/search/SearchControls.svelte";
	import SearchAllButton from "@/lib/search/SearchAllButton.svelte";
	import {
		hasPeopleSearch,
		parseSearchTypes,
		searchTypesParam,
		setSearchTypesOnUrl,
		type SelectableSearchType,
	} from "@/lib/search/searchTypes";
	import PageTitle from "@/lib/generic/PageTitle.svelte";
	import PersonPoster from "@/lib/poster/PersonPoster.svelte";

	let ownerId = $derived(page.params.id ?? "");
	let ownerUsername = $derived(page.params.username ?? "");
	let meta = $derived.by(() => ({ id: ownerId, username: ownerUsername }));

	let searchQuery = $derived(page.url.searchParams.get("query")?.trim() ?? "");
	let isSearching = $derived(searchQuery.length > 0);
	let searchTypes = $derived(
		parseSearchTypes(page.url.searchParams.get("type")),
	);
	let isPersonSearch = $derived(hasPeopleSearch(searchTypes));
	let searchScope = $derived(
		page.url.searchParams.get("scope") === "all" || isPersonSearch
			? "all"
			: "list",
	);
	let isGlobalSearch = $derived(isSearching && searchScope === "all");
	let globalSource = $derived.by(() => {
		const searches = (...types: SelectableSearchType[]) =>
			searchTypes.length === 0 ||
			types.some((type) => searchTypes.includes(type));
		const sources: string[] = [];
		if (searches(SearchType.movie, SearchType.show, SearchType.person)) {
			sources.push("TMDB");
		}
		if (searches(SearchType.game)) sources.push("IGDB");
		if (searches(SearchType.book)) sources.push("OpenLibrary");
		const last = sources.pop();
		return sources.length > 0 ? `${sources.join(", ")} and ${last}` : last;
	});
	let followBtnDisabled = $state(false);
	let user: PublicUser | undefined = $state();
	let loadedPublicUserKey = "";
	let viewerUserId = parseTokenPayload()?.userId;
	let isAuthenticated = $derived(Boolean(store.userInfo));
	let canFollow = $derived(isAuthenticated && viewerUserId !== Number(meta.id));

	let isFollowing = $derived(
		!!store.follows?.find((f) => f.followedUser.id === Number(meta.id)),
	);

	const scroll = infScroll({ callback: onScrollToBottom });
	const dataLoader = paginatedLoader<Media, SearchResponseMeta>(load);
	export const snapshot = createListSnapshot(dataLoader);
	let publicListOwner: PublicListNavigation = $derived({
		...meta,
		listDepth: publicListDetailDepth(page.url, page.state.publicListDepth),
	});

	let requestParams: Record<string, string> = $derived.by(() => {
		const params = { ...store.sortAndFiltersForQueryParams };
		if (!isSearching) return params;
		delete params.type;

		return {
			...params,
			query: searchQuery,
			scope: searchScope,
			...(searchTypesParam(searchTypes)
				? { type: searchTypesParam(searchTypes) }
				: {}),
		};
	});
	let requestKey = $derived(
		JSON.stringify({
			id: meta.id,
			username: meta.username,
			params: requestParams,
		}),
	);
	let nextLoadParams: {
		page: number;
		[x: string]: unknown;
	} = $derived({
		page: dataLoader.state.page + 1,
		...requestParams,
	});

	async function load(signal: AbortSignal) {
		console.debug("load: loadParams:", nextLoadParams);
		if (nextLoadParams.page === dataLoader.state.page) {
			console.warn("load: Already on this page, not loading it again!");
			return;
		}
		if (!meta.id || !meta.username) {
			console.warn("load: Missing id or username!");
			return;
		}
		const endpoint = isSearching
			? `/public/users/${meta.id}/${meta.username}/search`
			: `/public/users/${meta.id}/${meta.username}/watched`;
		const r = await noAuthReq.get<
			PaginationResponse<Media, SearchResponseMeta>
		>(endpoint, {
			params: nextLoadParams,
			signal,
		});
		scroll.dataLoaded();
		return r;
	}

	async function onScrollToBottom() {
		// If an error is being shown, no more infinite scroll.
		if (dataLoader.state.reqLoadError) {
			return;
		}
		console.debug("onScrollToBottom");
		await dataLoader.runFn();
	}

	// Handles the initial load and reloads when the owner, query, sort, or
	// non-search filters change.
	$effect(() => {
		if (requestKey) {
			untrack(() => {
				// We don't want state inside these funcs to become dependencies.
				dataLoader.reset();
				dataLoader.runFn();
			});
		}
	});

	async function getPublicUser(id: string, username: string) {
		return await noAuthReq.get<PublicUser>(`/public/users/${id}/${username}`);
	}

	async function follow() {
		followBtnDisabled = true;
		console.log(isFollowing);
		if (isFollowing) {
			await unfollowUser(Number(meta.id));
		} else {
			await followUser(Number(meta.id));
		}
		followBtnDisabled = false;
	}

	$effect(() => {
		const id = ownerId;
		const username = ownerUsername;
		if (!id || !username) {
			user = undefined;
			loadedPublicUserKey = "";
			return;
		}

		const userKey = `${id}/${username}`;
		if (userKey === loadedPublicUserKey) return;
		loadedPublicUserKey = userKey;
		user = undefined;
		getPublicUser(id, username)
			.then((u) => {
				if (loadedPublicUserKey === userKey) user = u;
			})
			.catch((err) => {
				console.error("getPublicUser failed!", err);
			});
	});

	$effect(() => {
		store.searchQuery = searchQuery;
	});

	function gotoListLocation(location: URL) {
		location.searchParams.delete("listDepth");
		const searchParams = location.searchParams.toString();
		goto(
			searchParams
				? resolve(
						`/lists/${page.params.id}/${page.params.username}?${searchParams}`,
					)
				: resolve(`/lists/${page.params.id}/${page.params.username}`),
			{
				state: publicListHistoryState(location, page.url, page.state),
			},
		);
	}

	function setActiveSearchTypes(types: SelectableSearchType[]) {
		const location = new URL(page.url);
		setSearchTypesOnUrl(location, types);
		window.scrollTo({ top: 0 });
		gotoListLocation(location);
	}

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

	function selectAllSearchTypes() {
		applyWatchedListState(defaultSearchState());
		setActiveSearchTypes([]);
	}

	function setSearchScope(global: boolean) {
		const location = new URL(page.url);
		if (global) {
			if (isGlobalSearch) return;
			location.searchParams.set("scope", "all");
		} else {
			if (!isGlobalSearch || isPersonSearch) return;
			location.searchParams.delete("scope");
		}
		window.scrollTo({ top: 0 });
		gotoListLocation(location);
	}

	onDestroy(() => {
		console.debug("PAGE DESTROYED");
		store.searchQuery = "";
		scroll.destroy();
		dataLoader.abortReq("page destroyed");
	});
</script>

<svelte:head>
	<title>{meta.username}'s Watched List</title>
</svelte:head>

{#snippet searchHeadingActions()}
	<SearchAllButton
		active={searchTypes.length === 0}
		disabled={dataLoader.state.reqLoading}
		onclick={selectAllSearchTypes}
	/>
{/snippet}

<div class="content" class:logged-out={!isAuthenticated}>
	<div class="inner">
		<a
			class="profile-return"
			href={resolve(`/lists/${meta.id}/${meta.username}`)}
			aria-label={`Back to ${meta.username}'s list`}
			onclick={(event) => backToPublicList(event, page.state.publicListDepth)}
		>
			<UserAvatar img={user?.avatar} />
		</a>
		<div class="basic-ctr">
			<div class="name-row">
				<a
					class="profile-return name"
					href={resolve(`/lists/${meta.id}/${meta.username}`)}
					onclick={(event) =>
						backToPublicList(event, page.state.publicListDepth)}
				>
					<h2 title={user?.username}>
						{meta.username}
					</h2>
				</a>
				<a
					class="stats-link"
					href={resolve("/(public)/lists/[id]/[username]/stats", {
						id: meta.id,
						username: meta.username,
					})}
				>
					Stats
				</a>
				{#if canFollow}
					<button
						class="plain follow"
						disabled={followBtnDisabled}
						onclick={follow}
						use:tooltip={{ text: isFollowing ? "Unfollow" : "Follow" }}
					>
						<Icon i={isFollowing ? "person-minus" : "person-add"} />
					</button>
				{/if}
			</div>
			{#if user?.bio}
				<span title={user?.bio}>{user?.bio}</span>
			{/if}
		</div>
	</div>
</div>

{#if !isSearching}
	<WatchedListShortcuts showGames={true} />
	<WatchedListCount
		totalResults={dataLoader.state.totalResults}
		hiddenResults={dataLoader.state.hiddenResults}
	/>
{/if}

{#if isSearching}
	<div class="search-results">
		<PageTitle title="Results" actions={searchHeadingActions}>
			<SearchControls
				activeTypes={searchTypes}
				global={isGlobalSearch}
				localLabel={`${meta.username}'s list`}
				disabled={dataLoader.state.reqLoading}
				showGames={true}
				onTypesChange={setActiveSearchTypes}
				onScopeChange={setSearchScope}
			/>
		</PageTitle>
	</div>
{/if}

<PosterList>
	{#if dataLoader.state.data?.length > 0}
		{#each dataLoader.state.data as w, i (`${i}-${w.type}`)}
			{#if w.type === MediaTypeE.tmdbPerson}
				<PersonPoster
					id={w.ids.tmdb}
					name={w.name}
					path={w.extPosterPath}
					{publicListOwner}
				/>
			{:else if w}
				<Poster
					watched={w.watched?.id ? w.watched : undefined}
					media={w}
					fluidSize={true}
					hideButtons={true}
					publicView={Boolean(w.watched?.id)}
					publicRatingSettings={w.watched?.id
						? {
								ratingSystem: user?.ratingSystem,
								ratingStep: user?.ratingStep,
							}
						: undefined}
					{publicListOwner}
				/>
			{/if}
		{/each}
	{:else if !dataLoader.state.reqLoading && !dataLoader.state.reqLoadError}
		<div class="empty-list">
			{#if isSearching}
				<Icon i="search" wh={80} />
				{#if isGlobalSearch}
					<h2 class="norm">No Results!</h2>
					<h4 class="norm">
						No {globalSource} results match “{searchQuery}”.
					</h4>
				{:else}
					<h2 class="norm">No results!</h2>
					<h4 class="norm">
						Nothing on {meta.username}'s list matches “{searchQuery}”.
					</h4>
				{/if}
				{#if !isGlobalSearch}
					<button class="search-global" onclick={() => setSearchScope(true)}>
						Search Global
					</button>
				{/if}
			{:else}
				<Icon i={store.hasActiveFilters ? "filter-circle" : "reel"} wh={80} />
				<h2 class="norm">This list is empty!</h2>
				<h4 class="norm">
					Come back later to see if they have added anything.
				</h4>
				{#if store.hasActiveFilters}
					<button onclick={() => clearActiveFilters()}>Clear Filters</button>
				{/if}
			{/if}
		</div>
	{/if}
</PosterList>

{#if dataLoader.state.reqLoading}
	<div style="margin-bottom: 60px;">
		<Spinner />
	</div>
{/if}

{#if dataLoader.state.reqLoadError}
	<div style="margin-bottom: 60px;">
		<Error
			pretty="Failed to load results!"
			error={dataLoader.state.reqLoadError}
			onRetry={() => {
				dataLoader.state.reqLoadError = undefined;
				dataLoader.runFn();
			}}
		/>
	</div>
{/if}

<style lang="scss">
	:global(:root.theme-dark) .stats-link {
		--stats-link-accent: #29acf4;
	}

	.stats-link {
		--stats-link-accent: #086fa8;
		display: inline-flex;
		flex: 0 0 auto;
		align-items: center;
		justify-content: center;
		padding: 7px 12px;
		border: 1px solid $accent-color;
		border-radius: 999px;
		background-color: $accent-color;
		color: $text-color;
		fill: currentColor;
		font-size: 14px;
		font-weight: 600;
		line-height: 1;
		text-decoration: none;
		white-space: nowrap;
		transition:
			background-color 150ms ease,
			border-color 150ms ease,
			color 150ms ease;

		&:focus-visible {
			outline: 2px solid $accent-color-hover;
			outline-offset: 3px;
		}
	}

	@media (hover: hover) {
		.stats-link:hover {
			background-color: color-mix(
				in srgb,
				var(--stats-link-accent) 12%,
				$bg-color
			);
			border-color: color-mix(in srgb, var(--stats-link-accent) 45%, $bg-color);
			color: var(--stats-link-accent);
		}
	}
	.content {
		display: flex;
		width: 100%;
		justify-content: center;
		/* Pulls the profile closer to the nav. */
		margin-top: -16px;

		.inner {
			display: flex;
			flex-flow: row;
			gap: 15px;
			justify-content: center;
			align-items: center;
			width: 100%;
			max-width: 1200px;
			margin: 20px 30px;
			margin-top: 0;
		}
	}

	.logged-out .inner {
		flex-flow: column;
		gap: 11px;
	}

	.logged-out .basic-ctr {
		text-align: center;

		.name-row {
			justify-content: center;
		}
	}

	button {
		width: max-content;
	}

	.profile-return {
		display: flex;
		color: inherit;
		text-decoration: none;

		&.name {
			min-width: 0;
		}
	}

	.search-results {
		width: 100%;
		max-width: 1200px;
		margin: 0 auto;
	}

	.basic-ctr {
		min-width: 200px;
		max-width: 300px;
		overflow: hidden;

		.name-row {
			display: flex;
			flex-flow: row;
			align-items: center;
			gap: 12px;

			h2 {
				overflow: hidden;
				text-overflow: ellipsis;
			}

			.follow {
				margin-left: auto;
				display: flex;
				flex: 0 0 auto;
				align-items: center;
				width: 28px;
				fill: $text-color;
			}
		}

		span {
			margin-top: 8px;
			font-family: monospace;
			overflow: hidden;
			text-overflow: ellipsis;
			display: -webkit-box;
			line-clamp: 2;
			-webkit-line-clamp: 2;
			-webkit-box-orient: vertical;
		}
	}

	.empty-list {
		display: flex;
		flex-flow: column;
		gap: 5px;
		align-items: center;
		max-width: 400px;

		h2 {
			margin-top: 10px;
		}

		h4 {
			font-weight: normal;
			text-align: center;
		}

		button {
			width: max-content;
			padding: 7px 12px;
			margin-top: 10px;
		}
	}

	@media screen and (max-width: 500px) {
		.content .inner {
			flex-flow: column;
			gap: 6px;
			margin-right: 15px;
			margin-left: 15px;
			text-align: center;
		}

		.basic-ctr .name-row {
			justify-content: center;

			.follow {
				margin-left: 0;
			}
		}
	}
</style>
