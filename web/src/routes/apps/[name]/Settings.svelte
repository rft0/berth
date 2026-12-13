<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { call, type App, type Volume } from '#lib/api.js';
	import { fleet } from '#lib/fleet.svelte.js';
	import { Task } from '#lib/task.svelte.js';
	import TaskStatus from '#lib/TaskStatus.svelte';

	let { app, changed }: { app: App; changed: () => Promise<void> } = $props();

	const isStatic = $derived(app.kind === 'static');
	const initial = untrack(() => app);

	let memory = $state<number | null>(initial.memory_mb);
	let cpus = $state<number | null>(initial.cpus || null);
	let port = $state<number | null>(initial.port || null);
	let health = $state(initial.health);
	let spa = $state(initial.spa);
	const limits = new Task();

	async function saveSettings(ev: SubmitEvent) {
		ev.preventDefault();
		const settings = isStatic
			? { spa }
			: { memory_mb: memory, cpus: cpus ?? 0, ...(app.worker ? {} : { port: port ?? 0, health: health.trim() }) };
		await limits.call('update', { app: app.name, settings });
		await changed();
	}

	let volumes = $state<Volume[]>([]);
	let path = $state('');
	const storage = new Task();

	let caddy = $state('');
	let savedCaddy = $state('');
	const web = new Task();

	const loadVolumes = async () => {
		volumes = (await call<Volume[] | null>('volume.list', { app: app.name })) ?? [];
	};
	onMount(() => {
		loadVolumes().catch((e) => (storage.error = e.message));
	});
	$effect(() => {
		if (!fleet.me?.admin) return;
		call<string>('caddy.get', { part: 'app', app: initial.name }).then(
			(text) => (caddy = savedCaddy = text),
			(e) => (web.error = e.message)
		);
	});

	async function changeVolume(method: string, at: string) {
		const ok = await storage.call(method, { app: app.name, path: at });
		await loadVolumes().catch((e) => (storage.error = e.message));
		await changed();
		return ok;
	}
	async function addVolume(ev: SubmitEvent) {
		ev.preventDefault();
		if (await changeVolume('volume.add', path.trim())) path = '';
	}

	async function saveCaddy(ev: SubmitEvent) {
		ev.preventDefault();
		const text = caddy;
		if (await web.call('caddy.set', { part: 'app', app: app.name, text: text.trim() })) savedCaddy = text;
	}

	let asking = $state(false);
	let dropData = $state(false);
	const deletion = new Task();

	async function remove() {
		if (await deletion.call('remove', { app: app.name, volumes: dropData })) {
			await goto('/apps');
			await fleet.load();
		} else await changed();
	}
</script>

<div class="grid halves">
	<section class="panel">
		<header><h2>{isStatic ? 'Unknown paths' : app.worker ? 'Limits' : 'Limits and health'}</h2></header>
		<form class="body" onsubmit={saveSettings}>
			{#if isStatic}
				<div class="seg">
					<button type="button" aria-pressed={!spa} onclick={() => (spa = false)}>Answer with 404</button>
					<button type="button" aria-pressed={spa} onclick={() => (spa = true)}>Show index.html</button>
				</div>
			{:else}
				<div class="fields">
					<div>
						<label class="label" for="memory">Memory limit in MB</label>
						<input class="input" id="memory" type="number" min="16" required bind:value={memory} />
					</div>
					<div>
						<label class="label" for="cpus">Cores, empty for no limit</label>
						<input class="input" id="cpus" type="number" min="0" step="any" placeholder="0.5" bind:value={cpus} />
					</div>
					{#if !app.worker}
						<div>
							<label class="label" for="port">Port, empty to detect it</label>
							<input class="input" id="port" type="number" min="1" max="65535" bind:value={port} />
						</div>
						<div>
							<label class="label" for="health">Health check path, optional</label>
							<input class="input" id="health" placeholder="/health" autocapitalize="none" spellcheck="false" bind:value={health} />
						</div>
					{/if}
				</div>
			{/if}
			<TaskStatus task={limits} />
			<div class="actions"><button class="button small" disabled={limits.busy}>{isStatic ? 'Save' : 'Save and restart'}</button></div>
		</form>
	</section>

	{#if !isStatic}
		<section class="panel">
			<header><h2>Folders that survive deployments</h2></header>
			{#if volumes.length}
				<ul class="rows">
					{#each volumes as v (v.path)}
						<li>
							<span class="code">{v.path}</span>
							<button class="button quiet" disabled={storage.busy} onclick={() => changeVolume('volume.remove', v.path)} aria-label="Detach {v.path}">Detach</button>
						</li>
					{/each}
				</ul>
			{/if}
			<form class="body" onsubmit={addVolume}>
				<label class="label" for="path">Add a folder inside the container. Everything else is lost on a new version</label>
				<div class="line">
					<input class="input" id="path" placeholder="/data" autocapitalize="none" spellcheck="false" required bind:value={path} />
					<button class="button small" disabled={storage.busy}>Add</button>
				</div>
				<TaskStatus task={storage} />
			</form>
		</section>
	{/if}

	{#if !app.worker && fleet.me?.admin}
		<section class="panel">
			<header><h2>Caddy</h2></header>
			<form class="body" onsubmit={saveCaddy}>
				<label class="label" for="caddy">Extra directives for this site, such as basic_auth or header</label>
				<textarea class="input code" id="caddy" spellcheck="false" bind:value={caddy}></textarea>
				<TaskStatus task={web} />
				<div class="actions"><button class="button small" disabled={web.busy || caddy === savedCaddy}>Save</button></div>
			</form>
		</section>
	{/if}

	<section class="panel">
		<header><h2>Delete</h2></header>
		<div class="body">
			{#if asking}
				<p>This deletes {app.name} with its settings, secrets and versions. It cannot be undone.</p>
				{#if volumes.length}
					<div class="seg">
						<button type="button" aria-pressed={!dropData} onclick={() => (dropData = false)}>Keep its folders</button>
						<button type="button" aria-pressed={dropData} onclick={() => (dropData = true)}>Delete them too</button>
					</div>
				{/if}
				<div class="actions">
					<button class="button small danger" disabled={deletion.busy} onclick={remove}>Delete {app.name}</button>
					<button class="button quiet" disabled={deletion.busy} onclick={() => (asking = false)}>Keep it</button>
				</div>
			{:else}
				<p class="muted">Removes the app, its settings, secrets and versions.</p>
				<div class="actions"><button class="button small danger" onclick={() => (asking = true)}>Delete this app</button></div>
			{/if}
			<TaskStatus task={deletion} />
		</div>
	</section>
</div>

<style>
	.grid {
		align-items: start;
	}
	.fields {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr));
		gap: 0.9rem 1rem;
	}
	.fields .label {
		margin-top: 0;
	}
	.actions {
		margin-top: 1rem;
	}
	.rows > * {
		padding-block: 0.5rem;
	}
	.rows .quiet {
		margin-right: -0.8rem;
	}
	.line {
		display: flex;
		gap: 0.5rem;
	}
	p {
		margin: 0 0 0.75rem;
	}
	.danger {
		color: var(--danger);
	}
</style>
