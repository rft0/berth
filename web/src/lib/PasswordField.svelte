<script lang="ts">
	import Eye from '@lucide/svelte/icons/eye';
	import EyeOff from '@lucide/svelte/icons/eye-off';

	interface Props {
		id: string;
		value: string;
		/** A password being chosen, not one that exists: it has a minimum length. */
		fresh?: boolean;
		label?: string;
	}
	let { id, value = $bindable(), fresh = false, label }: Props = $props();

	let visible = $state(false);
</script>

<div>
	<input
		class="input"
		{id}
		name={id}
		type={visible ? 'text' : 'password'}
		autocomplete={fresh ? 'new-password' : 'current-password'}
		minlength={fresh ? 12 : undefined}
		aria-label={label}
		required
		bind:value
	/>
	<button type="button" class="icon-button" aria-label={visible ? 'Hide password' : 'Show password'} onclick={() => (visible = !visible)}>
		{#if visible}<EyeOff size={19} strokeWidth={1.75} aria-hidden="true" />{:else}<Eye size={19} strokeWidth={1.75} aria-hidden="true" />{/if}
	</button>
</div>

<style>
	div {
		position: relative;
	}
	input {
		padding-right: 3rem;
	}
	/* Edge adds its own eye */
	input::-ms-reveal {
		display: none;
	}
	button {
		position: absolute;
		inset: 0 0.2rem 0 auto;
		height: 100%;
	}
</style>
