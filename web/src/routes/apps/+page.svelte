<script lang="ts">
	import type { App } from '#lib/api.js';
	import { fleet } from '#lib/fleet.svelte.js';
	import { Task } from '#lib/task.svelte.js';
	import AppTable from '#lib/AppTable.svelte';
	import Head from '#lib/Head.svelte';
	import TaskStatus from '#lib/TaskStatus.svelte';

	let search = $state('');
	let show = $state<'all' | 'running' | 'other'>('all');
	const task = new Task();

	const SHOW = [
		{ id: 'all', label: 'All' },
		{ id: 'running', label: 'Running' },
		{ id: 'other', label: 'Not running' }
	] as const;
	const found = $derived(
		fleet.apps?.filter(
			(a) =>
				(show === 'all' || (show === 'running') === (a.state === 'running')) &&
				[a.name, ...(a.domains ?? [])].some((text) => text.includes(search.trim().toLowerCase()))
		)
	);

	async function restart(app: App) {
		await task.call('restart', { app: app.name, trigger: 'dashboard' });
		await fleet.load();
	}
</script>

<svelte:head><title>Apps, berth</title></svelte:head>

<Head title="Apps"><a class="button primary small" href="/deploy">Deploy an image</a></Head>

{#if fleet.apps?.length}
	<div class="filters">
		<input class="input" type="search" aria-label="Search apps" placeholder="Search by name or domain" bind:value={search} />
		<div class="seg" role="group" aria-label="Status">
			{#each SHOW as { id, label } (id)}
				<button type="button" aria-pressed={show === id} onclick={() => (show = id)}>{label}</button>
			{/each}
		</div>
	</div>
	<TaskStatus {task} />
	<section class="panel">
		{#if found?.length}
			<AppTable apps={found} {restart} busy={task.busy} />
		{:else}
			<p class="muted">No app matches.</p>
		{/if}
	</section>
{:else if fleet.apps}
	<section class="panel">
		<p>Nothing is deployed yet. In a project folder on your PC, run:</p>
		<pre class="code">berth deploy my-app --domain my-app.example.com</pre>
	</section>
{/if}

<style>
	.filters {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
	}
	.filters .input {
		flex: 0 1 20rem;
		padding: 0.4rem 0.8rem;
		border-radius: 8px;
		font-size: 0.9375rem;
	}
	.panel {
		margin-top: 1rem;
		padding-top: 0.3rem;
	}
	p,
	pre {
		margin: 0;
		padding: 1rem 1.25rem;
	}
	pre {
		padding-top: 0;
	}
</style>
