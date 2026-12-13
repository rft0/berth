<script lang="ts">
	import { goto } from '$app/navigation';
	import { call } from '#lib/api.js';
	import { fleet } from '#lib/fleet.svelte.js';
	import { Task } from '#lib/task.svelte.js';
	import Head from '#lib/Head.svelte';
	import KeyValues, { blank, variables } from '#lib/KeyValues.svelte';
	import TaskStatus from '#lib/TaskStatus.svelte';

	let image = $state('');
	let app = $state('');
	let domain = $state('');
	let rows = $state([blank()]);
	let worker = $state(false);
	let port = $state<number | null>(null);
	const task = new Task();

	// an app that exists keeps its settings, so the form only asks for the image
	const existing = $derived(fleet.apps?.some((a) => a.name === app.trim()) ?? false);

	async function deploy(ev: SubmitEvent) {
		ev.preventDefault();
		const settings = existing ? {} : { worker, ...(port && !worker ? { port } : {}) };
		const ok = await task.run((onevent) =>
			call(
				'deploy',
				{
					app: app.trim(),
					source: 'registry',
					ref: image.trim(),
					trigger: 'dashboard',
					domains: domain.trim() && !worker && !existing ? [domain.trim()] : [],
					env: existing ? [] : variables(rows),
					settings
				},
				{ onevent }
			)
		);
		if (ok) {
			await fleet.load();
			await goto('/apps/' + app.trim());
		}
	}
</script>

<svelte:head><title>Deploy an image, berth</title></svelte:head>

<Head title="Deploy an image" parent={{ href: '/apps', label: 'Apps' }} />

<section class="panel">
	<form class="body" onsubmit={deploy}>
		<label class="label" for="image">Image</label>
		<input class="input" id="image" placeholder="ghcr.io/you/blog:latest" autocapitalize="none" spellcheck="false" required bind:value={image} />

		<label class="label" for="app">App name</label>
		<input class="input" id="app" placeholder="blog" autocapitalize="none" spellcheck="false" required bind:value={app} />

		{#if existing}
			<p class="notice">This app exists. It gets a new version and keeps its settings.</p>
		{:else}
			<span class="label" id="type">Type</span>
			<div class="seg" role="group" aria-labelledby="type">
				<button type="button" aria-pressed={!worker} onclick={() => (worker = false)}>Website or API</button>
				<button type="button" aria-pressed={worker} onclick={() => (worker = true)}>Worker without a web port</button>
			</div>

			{#if !worker}
				<label class="label" for="domain">Domain, optional. Its DNS record must point to this server</label>
				<input class="input" id="domain" placeholder="blog.example.com" autocapitalize="none" spellcheck="false" bind:value={domain} />

				<label class="label" for="port">Port, only if the image does not name one</label>
				<input class="input" id="port" type="number" inputmode="numeric" min="1" max="65535" placeholder="3000" bind:value={port} />
			{/if}

			<span class="label">Variables, optional. Paste a whole .env file into a key to fill them all</span>
			<KeyValues bind:rows />
		{/if}

		<TaskStatus {task} />
		<button class="button primary" disabled={task.busy}>{task.busy ? 'Deploying' : 'Deploy'}</button>
	</form>
</section>
<small class="hint">To deploy a project folder from your PC, run <code>berth deploy</code> in it.</small>

<style>
	.panel {
		max-width: 46rem;
	}
	.body {
		padding-top: 1.25rem;
	}
	.hint {
		display: block;
		margin-top: 1rem;
	}
	.button.primary {
		margin-top: 1.5rem;
	}
</style>
