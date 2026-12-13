<script lang="ts">
	import type { Snippet } from 'svelte';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';

	interface Props {
		title: string;
		/** The page above this one, as the way back. */
		parent?: { href: string; label: string };
		/** Right after the title, such as a state. */
		note?: Snippet;
		/** Buttons on the right. */
		children?: Snippet;
	}
	let { title, parent, note, children }: Props = $props();
</script>

<header>
	<div class="title">
		{#if parent}
			<a href={parent.href}>{parent.label}</a>
			<ChevronRight size={18} strokeWidth={1.75} color="var(--muted)" aria-hidden="true" />
		{/if}
		<h1>{title}</h1>
		{@render note?.()}
	</div>
	{#if children}<div class="actions">{@render children()}</div>{/if}
</header>

<style>
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem 1.5rem;
		min-height: 2.5rem;
		margin-bottom: 1.25rem;
	}
	.title {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem 0.5rem;
		min-width: 0;
	}
	h1 {
		margin-right: 0.5rem;
		overflow-wrap: anywhere;
	}
	a {
		color: var(--muted);
		font-size: var(--step-2);
		line-height: 1.2;
		text-decoration: none;
	}
	a:hover {
		color: var(--text);
	}
</style>
