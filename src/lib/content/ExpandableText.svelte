<script lang="ts">
	interface Props {
		text?: string;
		title?: string;
		style?: string;
		/** If the full text is shown. */
		extended?: boolean;
	}

	let { text, title, style, extended = $bindable(false) }: Props = $props();

	const splitText:
		| {
				// The preview we show.
				preview: string;
				rest?: string;
		  }
		| undefined = $derived.by(() => {
		if (!text) {
			return;
		}
		let index = text.indexOf("\n");
		if (index != -1) {
			// If index found..
			return {
				preview: text.slice(0, index),
				rest: text.slice(index + 2),
			};
		}
		return {
			preview: text,
		};
	});
</script>

<div {style}>
	{#if splitText}
		{#if title}
			<span>{title}</span>
		{/if}
		<p>
			{splitText.preview}
			{#if extended}
				<br /><br />{splitText.rest}
			{/if}
			{#if splitText.rest}
				<button class="plain" onclick={() => (extended = !extended)}>
					{extended ? "Less" : "More"}
				</button>
			{/if}
		</p>
	{/if}
</div>

<style lang="scss">
	div {
		display: flex;
		flex-flow: column;
		gap: 3px;

		span {
			font-weight: bold;
			font-size: 14px;
		}

		p {
			font-size: 14px;
			white-space: pre-line;
		}

		button {
			font-weight: bold;
			color: white;
		}
	}
</style>
