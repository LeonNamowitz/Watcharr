<script module lang="ts">
	import { SvelteMap } from "svelte/reactivity";

	interface SavedPerson {
		person: PersonDetailsResponse;
		owner?: PublicUser;
		credits: PersonCreditsResponse;
	}

	const MAX_SAVED_PERSONS = 10;
	// Keep large responses out of SvelteKit's sessionStorage snapshots.
	const savedPersons = new SvelteMap<string, SavedPerson>();
	let nextToken = 0;
</script>

<script lang="ts">
	import Error from "@/lib/Error.svelte";
	import Poster from "@/lib/poster/Poster.svelte";
	import PosterList from "@/lib/poster/PosterList.svelte";
	import Spinner from "@/lib/Spinner.svelte";
	import DropDown from "@/lib/DropDown.svelte";
	import type {
		DropDownItem,
		Media,
		PersonCreditsResponse,
		PersonDetailsResponse,
		PublicUser,
	} from "@/types";
	import { store } from "@/store.svelte";
	import { noAuthReq, req } from "@/lib/util/api.js";
	import { slowRequestSignal } from "@/lib/util/fetch";
	import Icon from "@/lib/Icon.svelte";
	import PageBackdrop from "@/lib/generic/PageBackdrop.svelte";
	import PosterImage from "@/lib/content/PosterImage.svelte";
	import ExpandableText from "@/lib/content/ExpandableText.svelte";
	import { resolve } from "$app/paths";
	import { authorPhotoUrl, bookCoverUrl } from "@/lib/util/openLibrary";
	import { isAuthorId, type PersonId } from "./personId";
	import {
		backToPublicList,
		publicListChild,
	} from "@/lib/util/listNavigation.svelte";
	import {
		readPersonPageState,
		savePersonPageState,
		type PersonCreditFilter,
		type PersonSortOption,
	} from "./personPageState";

	interface Props {
		personId: PersonId;
		publicOwner?: { id: string; username: string };
		publicListDepth?: number;
	}

	let { personId, publicOwner, publicListDepth }: Props = $props();

	let person: PersonDetailsResponse | undefined = $state();
	let owner: PublicUser | undefined = $state();
	let pageError: unknown | undefined = $state();
	let sortOption: PersonSortOption = $state("voteCount");
	let creditsType = $state("Acting");
	let credits: PersonCreditsResponse | undefined = $state();
	let creditFilter: PersonCreditFilter = $state("all");
	let bioExtended = $state(false);
	let stateReady = $state(false);
	/** Used to ignore responses that a newer request or a restore replaced. */
	let latestRequest = 0;

	let isPublic = $derived(Boolean(publicOwner));
	/** Authors come from OpenLibrary and have books, instead of TMDB credits. */
	let isAuthor = $derived(isAuthorId(personId));
	let backdropSrc = $derived.by(() => {
		const credit = credits?.credits?.[0];
		if (isAuthor) {
			return credit?.extPosterPath
				? bookCoverUrl(credit.extPosterPath)
				: undefined;
		}
		return credit?.extBackdropPath
			? `https://www.themoviedb.org/t/p/w1920_and_h800_multi_faces${credit.extBackdropPath}`
			: undefined;
	});
	let posterSrc = $derived.by(() => {
		if (!person?.extPosterPath) return;
		return isAuthor
			? authorPhotoUrl(person.extPosterPath)
			: `https://image.tmdb.org/t/p/w500${person.extPosterPath}`;
	});
	let publicNavigationOwner = $derived.by(() => {
		if (!publicOwner) return;
		return publicListChild(publicOwner, publicListDepth);
	});
	let pageKey = $derived(`${publicOwner?.id ?? "private"}:${personId}`);
	let creditsName = $derived(isAuthor ? "books" : "credits");
	let ownerName = $derived(owner?.username ?? publicOwner?.username ?? "");
	let ratingSortLabel = $derived(
		isPublic ? `${ownerName || "Owner"}'s rating` : "My rating",
	);
	let sortOptions: DropDownItem[] = $derived([
		{ id: "voteCount", value: "Popularity" },
		{ id: "newest", value: "Date - Newest" },
		{ id: "oldest", value: "Date - Oldest" },
		{ id: "ownerRating", value: ratingSortLabel },
	]);
	let ratingSettings = $derived({
		ratingSystem: owner?.ratingSystem,
		ratingStep: owner?.ratingStep,
	});

	let creditsTypeOptions = $derived(
		person?.creditTypes?.length ? person.creditTypes : ["Acting"],
	);

	$effect(() => {
		if (personId) fetchPersonData();
	});

	$effect(() => {
		if (sortOption && credits) sortCredits(sortOption);
	});

	$effect(() => {
		if (personId && person && stateReady) {
			savePersonPageState(
				personId,
				{
					sortOption,
					creditsType,
					creditFilter,
					highlightSeenPaused: store.highlightSeenPaused,
				},
				publicOwner?.id,
			);
		}
	});

	/** For page snapshots, so going back returns to the same place. */
	export function capture() {
		if (!stateReady || !person || !credits) return null;
		const token = `${Date.now()}-${nextToken++}`;
		savedPersons.set(
			token,
			$state.snapshot({ person, owner, credits }) as SavedPerson,
		);
		while (savedPersons.size > MAX_SAVED_PERSONS) {
			const oldest = savedPersons.keys().next().value;
			if (!oldest) break;
			savedPersons.delete(oldest);
		}
		return {
			key: pageKey,
			token,
			scrollY: window.scrollY,
			sortOption,
			creditsType,
			creditFilter,
			highlightSeenPaused: store.highlightSeenPaused,
			bioExtended,
		};
	}

	export function restore(snapshot: ReturnType<typeof capture>) {
		if (!snapshot || snapshot.key !== pageKey) return;
		const saved = savedPersons.get(snapshot.token);
		if (!saved) return;

		sortOption = snapshot.sortOption;
		creditsType = snapshot.creditsType;
		creditFilter = snapshot.creditFilter;
		store.highlightSeenPaused = snapshot.highlightSeenPaused;
		bioExtended = snapshot.bioExtended;
		person = saved.person;
		owner = saved.owner;
		credits = saved.credits;
		pageError = undefined;
		stateReady = true;
		// Queued before the posters render, so that PosterList sees the restored
		// position and skips its animation.
		requestAnimationFrame(() => window.scrollTo(0, snapshot.scrollY));
		// The watched state may have been changed on the page we came back from.
		updatePersonCredits().catch((err) =>
			console.warn("Refreshing restored credits failed", err),
		);
	}

	async function fetchPersonData() {
		const request = ++latestRequest;
		try {
			stateReady = false;
			bioExtended = false;
			person = undefined;
			pageError = undefined;
			credits = undefined;
			if (!personId) return;

			const path = isAuthor ? `book/author/${personId}` : `person/${personId}`;
			if (publicOwner) {
				const [newPerson, newOwner] = await Promise.all([
					noAuthReq.get<PersonDetailsResponse>(
						`/public/users/${publicOwner.id}/${publicOwner.username}/content/${path}`,
						{ signal: slowRequestSignal() },
					),
					noAuthReq.get<PublicUser>(
						`/public/users/${publicOwner.id}/${publicOwner.username}`,
					),
				]);
				if (request !== latestRequest) return;
				person = newPerson;
				owner = newOwner;
			} else {
				const newPerson = await req.get<PersonDetailsResponse>(
					isAuthor ? `/${path}` : `/content/${path}`,
					{ signal: slowRequestSignal() },
				);
				if (request !== latestRequest) return;
				person = newPerson;
				owner = undefined;
			}

			const savedState = readPersonPageState(personId, publicOwner?.id);
			const pickCreditsType = (type?: string) =>
				creditsTypeOptions.find((option) => option === type);
			sortOption =
				savedState?.sortOption ?? (isPublic ? "ownerRating" : "voteCount");
			creditFilter = savedState?.creditFilter ?? "all";
			store.highlightSeenPaused = savedState?.highlightSeenPaused ?? false;
			creditsType =
				pickCreditsType(savedState?.creditsType) ??
				pickCreditsType(person?.knownForDepartment) ??
				creditsTypeOptions[0];
			if (await updatePersonCredits(request)) stateReady = true;
		} catch (err) {
			if (request !== latestRequest) return;
			person = undefined;
			pageError = err;
		}
	}

	/** Returns false if the response was outdated and ignored. */
	async function updatePersonCredits(request = ++latestRequest) {
		const path = isAuthor
			? `book/author/${personId}/works`
			: `person/${personId}/credits`;
		const endpoint = publicOwner
			? `/public/users/${publicOwner.id}/${publicOwner.username}/content/${path}`
			: isAuthor
				? `/${path}`
				: `/content/${path}`;
		const response = publicOwner
			? await noAuthReq.get<PersonCreditsResponse>(endpoint, {
					params: { creditsType },
					signal: slowRequestSignal(),
				})
			: await req.get<PersonCreditsResponse>(endpoint, {
					params: { creditsType },
					signal: slowRequestSignal(),
				});
		if (request !== latestRequest) return false;
		// TMDB movie and tv ids overlap, so the type must match as well.
		response.credits = response.credits?.filter(
			(value, index, all) =>
				all.findIndex(
					(item) =>
						item.type === value.type &&
						item.ids.tmdb === value.ids.tmdb &&
						item.ids.ol === value.ids.ol,
				) === index,
		);
		// Sort before the first render. Reordering rebuilds the posters, which
		// would make them float in twice.
		credits = response;
		sortCredits(sortOption);
		return true;
	}

	function newestOldestSort(a: Media, b: Media, newestFirst: boolean) {
		if (!a.releaseDate && !b.releaseDate) return 0;
		if (!a.releaseDate) return newestFirst ? -1 : 1;
		if (!b.releaseDate) return newestFirst ? 1 : -1;
		const difference =
			new Date(b.releaseDate).valueOf() - new Date(a.releaseDate).valueOf();
		return newestFirst ? difference : -difference;
	}

	function sortCredits(option: PersonSortOption) {
		if (!credits?.credits) return;
		switch (option) {
			case "voteCount":
				credits.credits.sort(
					(a, b) => (b.ratingCount ?? 0) - (a.ratingCount ?? 0),
				);
				break;
			case "newest":
				credits.credits.sort((a, b) => newestOldestSort(a, b, true));
				break;
			case "oldest":
				credits.credits.sort((a, b) => newestOldestSort(a, b, false));
				break;
			case "ownerRating":
				// Fall back to popularity, so well known credits that aren't rated or
				// on the list don't get buried in the order TMDB returned them.
				credits.credits.sort(
					(a, b) =>
						(b.watched?.rating ?? -1) - (a.watched?.rating ?? -1) ||
						(b.ratingCount ?? 0) - (a.ratingCount ?? 0),
				);
				break;
		}
		credits.credits = credits.credits;
	}

	/**
	 * Sorting by rating already groups the seen credits, so highlighting is
	 * turned off for it. It can still be turned back on from the menu.
	 */
	function handleSortChange() {
		store.highlightSeenPaused = sortOption === "ownerRating";
	}

	function isWatchedCredit(credit: Media) {
		return (
			credit.watched?.status === "FINISHED" ||
			credit.watched?.status === "WATCHING" ||
			credit.watched?.status === "HOLD" ||
			credit.watched?.lastSeen != null
		);
	}

	function shouldShowCredit(credit: Media) {
		switch (creditFilter) {
			case "watched":
				return isWatchedCredit(credit);
			case "planned":
				return credit.watched?.status === "PLANNED";
			case "missing":
				return !credit.watched;
			default:
				return true;
		}
	}

	let creditCounts = $derived.by(() => {
		const allCredits = credits?.credits ?? [];
		return {
			all: allCredits.length,
			watched: allCredits.filter(isWatchedCredit).length,
			planned: allCredits.filter(
				(credit) => credit.watched?.status === "PLANNED",
			).length,
			missing: allCredits.filter((credit) => !credit.watched).length,
		};
	});
	let visibleCredits = $derived.by(() =>
		(credits?.credits ?? []).filter(shouldShowCredit),
	);
	let backToListHref = $derived.by(() => {
		if (!publicOwner) return;
		return resolve(`/lists/${publicOwner.id}/${publicOwner.username}`);
	});
</script>

<svelte:head>
	<title
		>{person?.name ? `${person.name} - ` : ""}{isPublic
			? `${ownerName}'s List`
			: "Person"}</title
	>
</svelte:head>

<div>
	{#if pageError}
		<Error pretty="Failed to load person!" error={pageError} />
	{:else if !person}
		<Spinner />
	{:else if Object.keys(person).length > 0}
		{#if backdropSrc}
			<PageBackdrop src={backdropSrc} coverUpBadBackdrop={isAuthor} />
		{/if}
		<div class="content">
			<div class="details-wrap">
				<div class="details-container">
					{#if posterSrc}
						<PosterImage src={posterSrc} />
					{/if}
					<div class="details">
						<span class="title-container">
							<a href={person.homepage} rel="external" target="_blank">
								{person.name}
							</a>
							<span></span>
						</span>
						<ExpandableText
							title="Biography"
							text={person.biography}
							bind:extended={bioExtended}
						/>
						<div class="detail-info">
							{#if person.knownForDepartment}
								<div>
									<span>Department</span><span>{person.knownForDepartment}</span
									>
								</div>
							{/if}
							{#if person.placeOfBirth}
								<div>
									<span>Born In</span><span>{person.placeOfBirth}</span>
								</div>
							{/if}
							{#if person.birthday}
								<div>
									<span>Born On</span>
									<span
										>{new Date(
											Date.parse(person.birthday),
										).toLocaleDateString()}</span
									>
								</div>
							{/if}
							{#if person.deathday}
								<div>
									<span>Died On</span>
									<span
										>{new Date(
											Date.parse(person.deathday),
										).toLocaleDateString()}</span
									>
								</div>
							{/if}
							{#if person.age}
								<div><span>Age</span><span>{person.age} Years</span></div>
							{/if}
						</div>
						{#if backToListHref}
							<div class="btns">
								<a
									class="btn back-to-list"
									href={backToListHref}
									onclick={(event) => backToPublicList(event, publicListDepth)}
								>
									Back to {ownerName}'s list
								</a>
							</div>
						{/if}
					</div>
				</div>
			</div>
		</div>

		{#if credits}
			{#if credits.credits && credits.credits.length > 0}
				<div
					class="filters"
					role="group"
					aria-label="Credit filters and sorting"
				>
					<div class="filter-heading">
						<div>
							<span class="filter-summary">
								Showing {visibleCredits.length} of {creditCounts.all}
								{creditsName}.
							</span>
						</div>
					</div>
					<div class="controls-row">
						{#if !isAuthor}
							<div class="filter-control">
								<span class="control-label">Credit type</span>
								<div class="dropdown-wrap">
									<DropDown
										bind:active={creditsType}
										placeholder="Acting"
										options={creditsTypeOptions}
										isDropDownItem={false}
										onChange={() => updatePersonCredits()}
										disabled={creditsTypeOptions.length < 2}
									/>
								</div>
							</div>
						{/if}
						<div class="filter-control sort-control">
							<span class="control-label">Sort by</span>
							<div class="dropdown-wrap">
								<DropDown
									bind:active={sortOption}
									placeholder="Popularity"
									options={sortOptions}
									isDropDownItem={true}
									onChange={handleSortChange}
								/>
							</div>
						</div>
					</div>
					<div class="credit-filter" role="group" aria-label="Show credits">
						<button
							class="plain"
							class:active={creditFilter === "all"}
							aria-pressed={creditFilter === "all"}
							onclick={() => (creditFilter = "all")}
						>
							<Icon i={isAuthor ? "book" : "film"} wh={17} />
							<span>All {creditsName}</span>
							<strong>{creditCounts.all}</strong>
						</button>
						<button
							class="plain"
							class:active={creditFilter === "watched"}
							aria-pressed={creditFilter === "watched"}
							onclick={() => (creditFilter = "watched")}
						>
							<Icon i="check" wh={17} />
							<span>{isAuthor ? "Read" : "Watched"}</span>
							<strong>{creditCounts.watched}</strong>
						</button>
						<button
							class="plain"
							class:active={creditFilter === "planned"}
							aria-pressed={creditFilter === "planned"}
							onclick={() => (creditFilter = "planned")}
						>
							<Icon i="calendar" wh={17} />
							<span>Planned</span>
							<strong>{creditCounts.planned}</strong>
						</button>
						<button
							class="plain"
							class:active={creditFilter === "missing"}
							aria-pressed={creditFilter === "missing"}
							onclick={() => (creditFilter = "missing")}
						>
							<Icon i="eye-closed" wh={17} />
							<span>Missing</span>
							<strong>{creditCounts.missing}</strong>
						</button>
					</div>
				</div>
				{#if visibleCredits.length > 0}
					<div class="page">
						<PosterList>
							{#each credits.credits as credit, index (`${index}-${credit.ids.tmdb ?? credit.ids.ol}`)}
								<Poster
									media={credit}
									bind:watched={credits.credits[index].watched}
									fluidSize
									hidden={!shouldShowCredit(credit)}
									dimmed={store.highlightSeen &&
										creditFilter === "all" &&
										isWatchedCredit(credit)}
									hideButtons={isPublic}
									publicView={isPublic}
									publicListOwner={publicNavigationOwner}
									publicRatingSettings={isPublic ? ratingSettings : undefined}
								/>
							{/each}
						</PosterList>
					</div>
				{:else}
					<div class="no-credits-message filtered-empty">
						<Icon i="filter-circle" wh={80} />
						<h2 class="norm">No {creditsName} in this view</h2>
						<h4 class="norm">
							Try another view to see more of {person.name}'s {creditsName}.
						</h4>
					</div>
				{/if}
			{:else}
				<div class="no-credits-message">
					<Icon i="star" wh={80} />
					<h2 class="norm">We found no {creditsName}!</h2>
					<h4 class="norm">It seems that this person has no {creditsName}.</h4>
				</div>
			{/if}
		{:else}
			<Spinner />
		{/if}
	{:else}
		<Error error="Person not found" pretty="Person not found" />
	{/if}
</div>

<style lang="scss">
	@use "../content/page.scss";

	.filters {
		display: flex;
		flex-flow: column;
		gap: 12px;
		margin: 4px auto 8px;
		padding: 14px 18px;
		width: calc(100% - 40px);
		max-width: 1200px;
		border: 1px solid rgba($color: $text-color, $alpha: 0.16);
		border-radius: 12px;
		background-color: rgba($color: $bg-color, $alpha: 0.72);
		box-shadow: 0 6px 18px rgba(0, 0, 0, 0.16);

		.filter-heading {
			display: flex;
			align-items: center;
			justify-content: space-between;
		}

		.filter-control {
			display: flex;
			flex-flow: column;
			gap: 4px;
			min-width: 0;
			width: 180px;
		}

		.control-label {
			display: block;
			font-size: 12px;
			color: rgba($color: $text-color, $alpha: 0.72);
		}

		.filter-summary {
			margin-left: 4px;
			font-size: 12px;
			color: rgba($color: $text-color, $alpha: 0.56);
		}

		.credit-filter {
			display: grid;
			grid-template-columns: repeat(4, minmax(0, 1fr));
			gap: 4px;
			padding: 4px;
			border: 1px solid rgba($color: $text-color, $alpha: 0.22);
			border-radius: 9px;
			background-color: rgba(0, 0, 0, 0.18);

			button {
				display: flex;
				align-items: center;
				gap: 7px;
				min-width: 0;
				padding: 8px 10px;
				border: 2px solid $text-color;
				border-radius: 6px;
				color: rgba($color: $text-color, $alpha: 0.76);
				fill: currentColor;
				font-size: 13px;
				text-align: start;
				transition:
					background-color 120ms ease,
					color 120ms ease;

				:global(svg) {
					flex: 0 0 auto;
				}

				span {
					overflow: hidden;
					text-overflow: ellipsis;
					white-space: nowrap;
				}

				strong {
					margin-left: auto;
					font-size: 12px;
					font-weight: normal;
					opacity: 0.7;
				}

				&:hover,
				&:focus-visible,
				&.active {
					color: $bg-color;
					background-color: $text-color;

					strong {
						opacity: 1;
					}
				}
			}
		}

		.controls-row {
			display: flex;
			align-items: flex-end;
			justify-content: space-between;
			gap: 14px;
			padding: 0 4px;

			.dropdown-wrap {
				width: 100%;

				:global(> div) {
					width: 100%;
				}

				:global(> div > button) {
					width: 100%;
					justify-content: space-between;
					text-align: start;
				}
			}
		}

		@media screen and (max-width: 600px) {
			width: calc(100% - 24px);
			padding: 12px;

			.credit-filter {
				grid-template-columns: repeat(2, minmax(0, 1fr));
			}

			.controls-row {
				display: grid;
				grid-template-columns: repeat(2, minmax(0, 1fr));
				gap: 8px;

				.filter-control {
					width: auto;
				}
			}

			.filter-summary {
				display: block;
				margin: 3px 0 0;
			}
		}
	}

	.content {
		position: relative;
		color: white;
		margin-bottom: 15px;

		.details-container .details {
			.title-container {
				a {
					color: white;
					text-decoration: none;
					font-size: 30px;
					font-weight: bold;
					padding-right: 3px;
				}

				span {
					font-size: 20px;
					color: rgba($color: #fff, $alpha: 0.7);
				}
			}

			.detail-info {
				display: flex;
				flex-wrap: wrap;
				gap: 15px 30px;
				margin-top: 10px;
				font-size: 14px;

				div {
					display: flex;
					flex-flow: column;

					span:first-child {
						font-weight: bold;
					}
				}
			}

			.btns {
				display: flex;
				flex-flow: row;
				flex-wrap: wrap;
				gap: 8px;
				margin-top: 18px;
			}
		}
	}

	.back-to-list {
		width: max-content;
		font-size: 14px;
	}

	.page {
		display: flex;
		flex-flow: column;
		align-items: center;
		gap: 30px;
		padding: 10px 0;
	}

	.no-credits-message {
		display: flex;
		flex-flow: column;
		gap: 5px;
		align-items: center;
		margin-top: 20px;

		h2 {
			margin-top: 10px;
		}

		h4 {
			font-weight: normal;
		}
	}
</style>
