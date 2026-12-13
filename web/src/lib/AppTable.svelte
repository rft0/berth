<script lang="ts">
	import ExternalLink from '@lucide/svelte/icons/external-link';
	import Play from '@lucide/svelte/icons/play';
	import RotateCw from '@lucide/svelte/icons/rotate-cw';
	import type { App } from './api';
	import { fleet } from './fleet.svelte';
	import { ago, percent, size } from './format';
	import Meter from './Meter.svelte';
	import Status from './Status.svelte';

	interface Props {
		apps: App[];
		/** Adds the buttons and the deployment time. */
		restart?: (app: App) => void;
		busy?: boolean;
	}
	let { apps, restart, busy = false }: Props = $props();

	const limit = (app: App) => app.memory_mb * 2 ** 20;
	const measured = (app: App) => app.kind !== 'static' && app.state === 'running';
</script>

<table class="table">
	<thead>
		<tr>
			<th class="app">App</th>
			<th>Status</th>
			<th class="wide">Processor</th>
			<th class="medium memory">Memory</th>
			{#if restart}<th class="wide">Deployed</th><th class="end"><span class="visually-hidden">Actions</span></th>{/if}
		</tr>
	</thead>
	<tbody>
		{#each apps as app (app.name)}
			<tr class="stretch">
				<td class="app">
					<a class="stretched" href="/apps/{app.name}">{app.name}</a>
					<small>{app.domains?.join(', ') || (app.worker ? 'Worker' : 'No domain yet')}</small>
				</td>
				<td><Status state={app.state} /></td>
				<td class="wide">{measured(app) ? percent(fleet.usage?.apps[app.name]?.cpu) : ''}</td>
				<td class="medium memory">
					{#if measured(app)}
						<span>{size(app.memory_used)} <span class="muted">of {size(limit(app))}</span></span>
						<Meter value={app.memory_used} max={limit(app)} label="Memory of {app.name}" />
					{:else if app.kind === 'static'}
						<span class="muted">Static site</span>
					{/if}
				</td>
				{#if restart}
					<td class="wide muted">{app.deployed_at ? ago(app.deployed_at) : 'Never'}</td>
					<td class="end">
						<div class="tools">
							{#if app.domains?.length && app.state === 'running'}
								<a class="icon-button wide" href="https://{app.domains[0]}" target="_blank" rel="noreferrer" aria-label="Open {app.domains[0]}" title="Open the site">
									<ExternalLink size={17} strokeWidth={1.75} aria-hidden="true" />
								</a>
							{/if}
							{#if app.deployment && (app.kind !== 'static' || app.state === 'stopped')}
								{@const label = app.state === 'stopped' ? 'Start' : 'Restart'}
								<button class="icon-button" type="button" disabled={busy} aria-label="{label} {app.name}" title={label} onclick={() => restart(app)}>
									{#if app.state === 'stopped'}<Play size={17} strokeWidth={1.75} aria-hidden="true" />{:else}<RotateCw size={17} strokeWidth={1.75} aria-hidden="true" />{/if}
								</button>
							{/if}
						</div>
					</td>
				{/if}
			</tr>
		{/each}
	</tbody>
</table>

<style>
	/* takes the width that the others leave, and cuts long domains off */
	.app {
		width: 100%;
		max-width: 0;
	}
	.app :is(a, small) {
		display: block;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	td:not(.app) {
		white-space: nowrap;
	}
	a.stretched {
		font-size: 1rem;
		font-weight: 600;
	}
	td.memory > span {
		min-width: 7.5rem;
	}
	@container (min-width: 46rem) {
		.app {
			width: 34%;
		}
		.memory {
			width: 26%;
		}
	}
	td.memory > span {
		display: block;
		margin-bottom: 0.3rem;
	}
	td.memory > span.muted:only-child {
		margin: 0;
	}
	.tools {
		display: flex;
		justify-content: flex-end;
	}
	.icon-button {
		position: relative;
		z-index: 1;
		width: 2.1rem;
		height: 2.1rem;
	}
	.icon-button:hover {
		background: var(--raised);
	}
</style>
