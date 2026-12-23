<script lang="ts">
	import type { Snapshot } from "@sveltejs/kit";
	import PersonPage from "@/lib/person/PersonPage.svelte";

	let { data } = $props();

	let personPage: PersonPage;
	export const snapshot: Snapshot<ReturnType<PersonPage["capture"]>> = {
		capture: () => personPage.capture(),
		restore: (saved) => personPage.restore(saved),
	};
</script>

<PersonPage bind:this={personPage} personId={data.personId} />
