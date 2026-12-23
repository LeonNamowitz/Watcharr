<script lang="ts">
	import type { SupportedMedia, Watched, WatchedStatus } from "@/types";
	import Rating from "../rating/Rating.svelte";
	import Status from "../Status.svelte";
	import MyThoughts from "./MyThoughts.svelte";
	import Playtime from "./Playtime.svelte";
	import { formatDateDDMMYYYY } from "../util/helpers";

	interface Props {
		watched?: Watched;
		type: SupportedMedia;
		contentTitle?: string;
		onRatingChanged: (newRating: number) => Promise<boolean>;
		onStatusChanged: (newStatus: WatchedStatus) => Promise<boolean>;
		onThoughtsChanged: (newThoughts: string) => Promise<boolean>;
		onPlaytimeChanged?: (newHours?: number) => Promise<boolean>;
	}

	let {
		watched,
		type,
		contentTitle,
		onRatingChanged,
		onStatusChanged,
		onThoughtsChanged,
		onPlaytimeChanged,
	}: Props = $props();

	let lastSeen = $derived(formatDateDDMMYYYY(watched?.lastSeen));
	let playsLabel = $derived.by(() => {
		const label = type === "book" ? "Read" : "Play";
		return (watched?.plays ?? 0) > 1 ? `${label}s` : label;
	});
	let lastSeenLabel = $derived(onPlaytimeChanged ? "Last" : "Last");
</script>

<div class="review">
	<Rating rating={watched?.rating} onChange={onRatingChanged} />
	<Status {type} status={watched?.status} onChange={onStatusChanged} />
	{#if watched}
		{#if onPlaytimeChanged}
			<Playtime hours={watched.playtimeHours} onChange={onPlaytimeChanged} />
		{/if}
		<MyThoughts
			{contentTitle}
			thoughts={watched?.thoughts}
			onChange={onThoughtsChanged}
		/>
		{#if (typeof watched.plays == "number" && watched.plays > 0) || lastSeen}
			<div class="watch-summary">
				{#if typeof watched.plays == "number" && watched.plays > 0}
					<span>
						{watched.plays}
						{playsLabel}
					</span>
				{/if}
				{#if lastSeen}
					<span class="last-seen">{lastSeenLabel}: {lastSeen}</span>
				{/if}
			</div>
		{/if}
	{/if}
</div>

<style lang="scss">
	.review {
		display: flex;
		flex-flow: column;
		gap: 10px;
		width: 100%;
		max-width: 380px;
		color: $text-color;
		margin-left: auto;
		margin-right: auto;
		margin-top: 22px;

		@media screen and (max-width: 420px) {
			max-width: 340px;
		}
	}

	.watch-summary {
		display: flex;
		justify-content: space-between;
		gap: 12px;

		.last-seen {
			margin-left: auto;
			text-align: right;
		}
	}
</style>
