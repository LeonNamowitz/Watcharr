<script lang="ts">
	import PageTitle from "@/lib/generic/PageTitle.svelte";
	import ActiveRefiners from "./ActiveRefiners.svelte";

	interface Props {
		title?: string;
		totalResults: number;
		hiddenResults: number;
	}

	let { title = "List", totalResults, hiddenResults }: Props = $props();

	let countBadge = $derived(
		hiddenResults
			? `${totalResults} of ${totalResults + hiddenResults}`
			: totalResults,
	);
</script>

<div>
	<PageTitle {title} {countBadge}>
		<ActiveRefiners />
	</PageTitle>
</div>

<style lang="scss">
	div {
		width: 100%;
		max-width: 1200px;
		margin: 0 auto;
	}
</style>
