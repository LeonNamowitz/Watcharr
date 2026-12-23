<script lang="ts">
	interface Props {
		totalResults: number;
		hiddenResults: number;
	}

	let { totalResults, hiddenResults }: Props = $props();

	let maxResults = $derived(totalResults + hiddenResults);
	let unit = $derived(maxResults === 1 ? "item" : "items");
</script>

<!-- Always rendered, so the posters don't move when the count loads in. -->
<div class="list-count" aria-live="polite">
	{#if maxResults > 0}
		<strong>{totalResults.toLocaleString()}</strong>
		{#if hiddenResults > 0}
			of {maxResults.toLocaleString()}
		{/if}
		{unit}
	{/if}
</div>

<style lang="scss">
	.list-count {
		height: 18px;
		/* Sits inside the existing gap above the posters, without adding to it. */
		margin: -7px 0 -11px;
		font-size: 13px;
		line-height: 18px;
		text-align: center;
		color: color-mix(in srgb, $text-color 65%, $bg-color);

		strong {
			color: $text-color;
		}
	}
</style>
