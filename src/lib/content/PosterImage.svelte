<script lang="ts">
	interface Props {
		src: string;
		// Used if `src` fails to load.
		fallback?: string;
		alt?: string;
		fluid?: boolean;
		loading?: "eager" | "lazy";
	}

	let {
		src,
		fallback,
		alt = "",
		fluid = false,
		loading = "eager",
	}: Props = $props();

	let failedSrc = $state<string>();
</script>

<img
	src={fallback && failedSrc === src ? fallback : src}
	{alt}
	{loading}
	class:fluid
	onerror={() => (failedSrc = src)}
/>

<style lang="scss">
	img.fluid {
		width: 100%;
		height: 100%;
		object-fit: cover;
		border-radius: inherit;
		box-shadow: none;
	}
	img {
		width: 245px;
		height: 100%;
		/* Reserve the space until the image loads, so the page does not shift. */
		aspect-ratio: auto 2 / 3;
		box-shadow: 0px 0px 14px -4px #000;
		border-radius: 12px;
	}
</style>
