<script lang="ts">
	import type { Snippet } from 'svelte';

	let { label, value, children }: { label: string; value: string; children?: Snippet } = $props();
</script>

<div class="panel">
	<small>{label}</small>
	<strong>{value}</strong>
	{@render children?.()}
</div>

<style>
	.panel {
		display: flex;
		flex-direction: column;
		gap: 0.35rem;
		padding: 0.9rem 1.1rem 1rem;
	}
	strong {
		font-size: 1.5rem;
		font-weight: 600;
		letter-spacing: -0.01em;
		line-height: 1.2;
	}
</style>
