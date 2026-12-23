<script lang="ts">
	interface Props {
		label?: string;
		/**
		 * As you'd expect:
		 * undefined = unset
		 * false = no/exclude
		 * true = yes/include
		 */
		value?: boolean | undefined;
		onSwitch?: (on: boolean | undefined) => void;
	}

	let { label, value = $bindable(), onSwitch = () => {} }: Props = $props();

	const name = $props.id();
</script>

<div class="toggle-pill-color" role="radiogroup" aria-label={label}>
	<label class="false">
		<input
			type="radio"
			value={false}
			aria-label="Without"
			{name}
			bind:group={value}
			onchange={() => onSwitch(false)}
		/>
	</label>
	<label>
		<input
			type="radio"
			value={undefined}
			aria-label="Any"
			{name}
			bind:group={value}
			onchange={() => onSwitch(undefined)}
		/>
	</label>
	<label class="true">
		<input
			type="radio"
			value={true}
			aria-label="With"
			{name}
			bind:group={value}
			onchange={() => onSwitch(true)}
		/>
	</label>
	<div class="ball"></div>
</div>

<style lang="scss">
	/* Styling matches our <Checkbox \> (aka switch) component */
	.toggle-pill-color {
		display: flex;
		flex-flow: row;
		height: 1.6em;
		background-color: $accent-color;
		border-radius: 16px;
		position: relative;
		user-select: none;

		&:has(input:focus-visible) {
			outline: 2px solid $text-color;
			outline-offset: 2px;
		}

		&:has(label.false input:checked) {
			background-color: $error;

			.ball {
				left: 3px;
				transform: translateX(0%);
			}
		}

		&:has(label.true input:checked) {
			background-color: $success;

			.ball {
				left: calc(100% - 3px);
				transform: translateX(-100%);
			}
		}

		label {
			cursor: pointer;

			&:first-of-type {
				padding-right: 10px;
			}

			&:last-of-type {
				padding-left: 10px;
			}

			input {
				opacity: 0;
				cursor: pointer;
			}
		}

		.ball {
			width: 19.2px;
			height: 19.2px;
			border-radius: 1em;
			background: #fff;
			position: absolute;
			left: 50%;
			transform: translateX(-50%);
			top: 0.2em;
			transition: all 0.2s ease-in-out;
		}
	}
</style>
