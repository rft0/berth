<script lang="ts">
	import { call, usage, type App, type Deployment, type Usage } from '#lib/api.js';
	import { fleet } from '#lib/fleet.svelte.js';
	import { ago, percent, size } from '#lib/format.js';
	import { Task } from '#lib/task.svelte.js';
	import Chart from '#lib/Chart.svelte';
	import Meter from '#lib/Meter.svelte';
	import Range from '#lib/Range.svelte';
	import Tile from '#lib/Tile.svelte';
	import TaskStatus from '#lib/TaskStatus.svelte';

	let { app, version, changed }: { app: App; version: number; changed: () => Promise<void> } = $props();

	let deployments = $state<Deployment[]>([]);
	let measured = $state<Usage>();
	const on = $derived(app.state === 'running');
	const limit = $derived(app.memory_mb * 2 ** 20);

	$effect(() => {
		void fleet.usage; // draw again whenever the layout has fresh numbers
		if (app.kind === 'static') return;
		usage(fleet.range, app.name).then(
			(u) => (measured = u),
			(e) => (fleet.error = e.message)
		);
	});

	let domain = $state('');
	const domains = new Task();
	const versions = new Task();

	$effect(() => {
		void version;
		call<Deployment[] | null>('deployments', { app: app.name, limit: 20 }).then(
			(list) => (deployments = list ?? []),
			(e) => (versions.error = e.message)
		);
	});

	async function add(ev: SubmitEvent) {
		ev.preventDefault();
		if (await domains.call('domain.add', { app: app.name, host: domain })) {
			domain = '';
			await changed();
		}
	}
	async function remove(host: string) {
		if (await domains.call('domain.remove', { app: app.name, host })) await changed();
	}
	async function rollback(id: number) {
		await versions.call('rollback', { app: app.name, id });
		await changed();
	}

	const STATUS = { deploying: 'Deploying', active: 'Current', retired: 'Replaced', failed: 'Failed', pruned: 'No longer stored' };
	const image = (d: Deployment) => d.image.slice(d.image.lastIndexOf(':') + 1);
	const active = $derived(deployments.find((d) => d.status === 'active'));
</script>

{#if app.kind !== 'static'}
	<div class="grid tiles">
		<Tile label="Processor" value={on ? percent(fleet.usage?.apps[app.name]?.cpu) : 'Off'}>
			<Meter value={on ? (fleet.usage?.apps[app.name]?.cpu ?? 0) : 0} max={100} label="Processor use" />
			<small>{app.cpus ? `Limited to ${app.cpus} ${app.cpus === 1 ? 'core' : 'cores'}` : 'of the whole server, no limit'}</small>
		</Tile>
		<Tile label="Memory" value={on ? size(app.memory_used) : 'Off'}>
			<Meter value={on ? app.memory_used : 0} max={limit} label="Memory use" />
			<small>{size(limit)} limit</small>
		</Tile>
		<Tile label="Last deployment" value={app.deployed_at ? ago(app.deployed_at) : 'Never'}>
			<small>{active?.trigger ? `Started by ${active.trigger}` : ''}</small>
		</Tile>
	</div>
	{#if measured}
		<Range />
		<div class="grid halves">
			<Chart title="Processor" series={measured.cpu} to={measured.to} step={measured.step} format={percent} />
			<Chart title="Memory" series={measured.mem} to={measured.to} step={measured.step} max={limit} format={size} />
		</div>
	{/if}
{/if}

<div class="grid" class:main-side={!app.worker}>
	<section class="panel">
		<header><h2>Versions</h2></header>
		<div class="message"><TaskStatus task={versions} /></div>
		{#if deployments.length}
			<table class="table">
				<thead><tr><th>Result</th><th class="wide">Started by</th><th class="medium">When</th><th><span class="visually-hidden">Actions</span></th></tr></thead>
				<tbody>
					{#each deployments as d (d.id)}
						<tr>
							<td>
								<span class:bad={d.status === 'failed'} class:muted={d.status === 'pruned' || d.status === 'retired'}>{STATUS[d.status]}</span>
								<small>{d.error || (app.kind === 'static' ? '' : image(d))}</small>
							</td>
							<td class="wide muted">{d.trigger}</td>
							<td class="medium muted">{ago(d.created_at)}</td>
							<td class="end">
								{#if d.status === 'retired' && d.image !== active?.image}
									<button class="button small" disabled={versions.busy} onclick={() => rollback(d.id)}>Go back to this</button>
								{:else if d.status === 'failed' && app.kind !== 'static'}
									<a class="button small" href="?tab=logs&deployment={d.id}">Show output</a>
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{:else}
			<div class="body muted">Not deployed yet.</div>
		{/if}
	</section>

	{#if !app.worker}
		<section class="panel">
			<header><h2>Domains</h2></header>
			{#if app.domains?.length}
				<ul class="rows">
					{#each app.domains as host (host)}
						<li>
							<a class="host" href="https://{host}" target="_blank" rel="noreferrer">{host}</a>
							<button class="button quiet" disabled={domains.busy} onclick={() => remove(host)} aria-label="Remove {host}">Remove</button>
						</li>
					{/each}
				</ul>
			{/if}
			<form class="body" onsubmit={add}>
				<label class="label" for="domain">Add a domain. Its DNS record must point to this server</label>
				<div class="line">
					<input class="input" id="domain" placeholder="www.example.com" autocapitalize="none" spellcheck="false" required bind:value={domain} />
					<button class="button small" disabled={domains.busy}>Add</button>
				</div>
				<TaskStatus task={domains} />
			</form>
		</section>
	{/if}
</div>

<style>
	.host {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.rows > * {
		padding-block: 0.5rem;
	}
	.rows .quiet {
		margin-right: -0.8rem;
	}
	.message {
		padding: 0 1.25rem;
	}
	.line {
		display: flex;
		gap: 0.5rem;
	}
	td .button {
		white-space: nowrap;
	}
</style>
