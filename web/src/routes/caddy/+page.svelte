<script lang="ts">
	import { onMount } from 'svelte';
	import { call } from '#lib/api.js';
	import { Task } from '#lib/task.svelte.js';
	import Head from '#lib/Head.svelte';
	import TaskStatus from '#lib/TaskStatus.svelte';

	type Part = 'extra' | 'global' | 'full';
	const PARTS: { id: Part; label: string; hint: string }[] = [
		{ id: 'extra', label: 'Extra sites', hint: 'Whole sites for things that berth does not run, as in a Caddyfile' },
		{ id: 'global', label: 'Global options', hint: 'Lines for the options block at the top, such as email you@example.com' },
		{ id: 'full', label: 'Complete file', hint: 'What Caddy runs right now' }
	];

	let part = $state<Part>('extra');
	// edits survive a look at another part
	const files = $state<Record<Part, { text: string; saved: string } | undefined>>({ extra: undefined, global: undefined, full: undefined });
	const file = $derived(files[part]);
	const task = new Task();

	async function open(next: Part) {
		part = next;
		if (files[next] && next !== 'full') return;
		await task.run(async () => {
			const text = next === 'full' ? await call<string>('caddy.full') : await call<string>('caddy.get', { part: next });
			files[next] = { text, saved: text };
		});
	}
	onMount(() => open('extra'));

	async function save(ev: SubmitEvent) {
		ev.preventDefault();
		if (!file) return;
		const text = file.text;
		if (await task.call('caddy.set', { part, text: text.trim() })) file.saved = text;
	}
</script>

<svelte:head><title>Web server, berth</title></svelte:head>

<Head title="Web server" />

<div class="seg">
	{#each PARTS as { id, label } (id)}
		<button type="button" aria-pressed={part === id} disabled={task.busy} onclick={() => open(id)}>{label}</button>
	{/each}
</div>

{#each PARTS.filter((p) => p.id === part) as { id, hint } (id)}
	<section class="panel">
		{#if id === 'full'}
			<div class="body">
				<span class="label">{hint}</span>
				{#if file}<pre class="code">{file.text.trimEnd()}</pre>{/if}
				<TaskStatus {task} />
			</div>
		{:else}
			<form class="body" onsubmit={save}>
				<label class="label" for="text">{hint}</label>
				{#if file}
					<textarea class="input code" id="text" spellcheck="false" bind:value={file.text}></textarea>
				{/if}
				<TaskStatus {task} />
				<div class="actions">
					<button class="button small" disabled={task.busy || !file || file.text === file.saved}>Save</button>
					<small>Caddy checks it first. If there is a mistake, nothing changes.</small>
				</div>
			</form>
		{/if}
	</section>
{/each}

<style>
	.panel {
		margin-top: 1rem;
	}
	.body {
		padding-top: 1rem;
	}
	.panel .label {
		margin-top: 0;
	}
	textarea {
		height: calc(100dvh - 21rem);
		min-height: 16rem;
	}
	.actions {
		margin-top: 1rem;
	}
</style>
