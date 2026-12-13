<script lang="ts">
	import '../app.css';
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { fleet } from '#lib/fleet.svelte.js';
	import Sidebar from '#lib/Sidebar.svelte';

	let { children } = $props();

	const bare = $derived(page.route.id?.startsWith('/auth/') ?? false);

	// fresh numbers while somebody looks at them
	$effect(() => {
		if (bare) return;
		void fleet.range;
		untrack(() => fleet.load());
		const timer = setInterval(() => !document.hidden && fleet.load(), 15_000);
		return () => clearInterval(timer);
	});
</script>

<svelte:document onvisibilitychange={() => !bare && !document.hidden && fleet.load()} />

{#if bare}
	{@render children()}
{:else}
	<div class="shell">
		<Sidebar />
		<div class="content">
			<main class="page">
				<p class="error" role="alert">{fleet.error}</p>
				{@render children()}
			</main>
		</div>
	</div>
{/if}

<style>
	.shell {
		display: grid;
		grid-template-columns: 14rem minmax(0, 1fr);
		min-height: 100dvh;
	}
	.content {
		container-type: inline-size;
	}
	.error:not(:empty) {
		margin: 0 0 1rem;
	}
	@media (max-width: 47.99rem) {
		.shell {
			grid-template-columns: 3.5rem minmax(0, 1fr);
		}
	}
	@media (max-width: 26.99rem) {
		.shell {
			display: block;
		}
	}
</style>
