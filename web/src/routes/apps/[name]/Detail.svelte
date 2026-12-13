<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import ExternalLink from '@lucide/svelte/icons/external-link';
	import { fleet } from '#lib/fleet.svelte.js';
	import { Task } from '#lib/task.svelte.js';
	import Head from '#lib/Head.svelte';
	import Status from '#lib/Status.svelte';
	import TaskStatus from '#lib/TaskStatus.svelte';
	import Logs from './Logs.svelte';
	import Overview from './Overview.svelte';
	import Settings from './Settings.svelte';
	import Variables from './Variables.svelte';

	let { name }: { name: string } = $props();

	const tab = $derived(page.url.searchParams.get('tab') ?? 'overview');
	const app = $derived(fleet.apps?.find((a) => a.name === name));
	let version = $state(0); // goes up after every change, so that lists reload
	const task = new Task();

	const TABS = $derived([
		{ id: 'overview', label: 'Overview' },
		...(app?.kind === 'static' ? [] : [{ id: 'logs', label: 'Logs' }, { id: 'variables', label: 'Variables' }]),
		{ id: 'settings', label: 'Settings' }
	]);

	async function changed() {
		await fleet.load();
		version++;
	}
	async function act(method: string) {
		await task.call(method, { app: name, trigger: 'dashboard' });
		await changed();
	}

	const open = (id: string) => goto(id === 'overview' ? '?' : '?tab=' + id, { replace: true, reset: false });
</script>

<svelte:head><title>{name}, berth</title></svelte:head>

{#snippet state()}{#if app}<Status state={app.state} />{/if}{/snippet}

<Head title={name} parent={{ href: '/apps', label: 'Apps' }} note={state}>
	{#if app?.domains?.length}
		<a class="button quiet" href="https://{app.domains[0]}" target="_blank" rel="noreferrer">
			<ExternalLink size={16} strokeWidth={1.75} aria-hidden="true" />{app.domains[0]}
		</a>
	{/if}
	{#if app?.deployment}
		{#if app.state === 'stopped'}
			<button class="button small" disabled={task.busy} onclick={() => act('restart')}>Start</button>
		{:else}
			{#if app.kind !== 'static'}
				<button class="button small" disabled={task.busy} onclick={() => act('restart')}>Restart</button>
			{/if}
			<button class="button small" disabled={task.busy} onclick={() => act('stop')}>Stop</button>
		{/if}
	{/if}
</Head>

{#if app}
	<div class="seg">
		{#each TABS as { id, label } (id)}
			<button type="button" aria-pressed={tab === id} onclick={() => open(id)}>{label}</button>
		{/each}
	</div>
	<TaskStatus {task} />

	{#if tab === 'logs'}
		<Logs {name} deployment={Number(page.url.searchParams.get('deployment') ?? 0)} active={app.deployment} />
	{:else if tab === 'variables'}
		<Variables {name} {version} {changed} />
	{:else if tab === 'settings'}
		<Settings {app} {changed} />
	{:else}
		<Overview {app} {version} {changed} />
	{/if}
{:else if fleet.apps}
	<p class="muted">There is no app named {name}.</p>
{/if}
