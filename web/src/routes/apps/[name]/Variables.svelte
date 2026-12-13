<script lang="ts">
	import { call, type Variable } from '#lib/api.js';
	import { Task } from '#lib/task.svelte.js';
	import KeyValues, { blank, variables } from '#lib/KeyValues.svelte';
	import TaskStatus from '#lib/TaskStatus.svelte';

	let { name, version, changed }: { name: string; version: number; changed: () => Promise<void> } = $props();

	let list = $state<Variable[]>([]);
	let rows = $state([blank()]);
	const added = $derived(variables(rows));
	const task = new Task();

	$effect(() => {
		void version;
		call<Variable[] | null>('env.list', { app: name }).then(
			(vars) => (list = vars ?? []),
			(e) => (task.error = e.message)
		);
	});

	async function save(ev: SubmitEvent) {
		ev.preventDefault();
		if (await task.call('env.set', { app: name, vars: added, restart: true })) rows = [blank()];
		await changed();
	}
	async function remove(key: string) {
		await task.call('env.unset', { app: name, key, restart: true });
		await changed();
	}
</script>

<div class="grid halves">
	<section class="panel">
		<header><h2>Variables</h2></header>
		{#if list.length}
			<table class="table">
				<tbody>
					{#each list as v (v.key)}
						<tr>
							<td class="code">{v.key}</td>
							<td class="value">{#if v.secret}<span class="muted">Secret</span>{:else}<span class="code">{v.value}</span>{/if}</td>
							<td class="end">
								<button class="button quiet" disabled={task.busy} onclick={() => remove(v.key)} aria-label="Remove {v.key}">Remove</button>
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{:else}
			<div class="body muted">No variables yet.</div>
		{/if}
	</section>

	<section class="panel">
		<header><h2>Add or replace</h2></header>
		<form class="body" onsubmit={save}>
			<span class="label">Paste a whole .env file into a key to fill them all</span>
			<KeyValues bind:rows />
			<TaskStatus {task} />
			<div class="actions">
				<button class="button small" disabled={task.busy || !added.length}>Save and restart</button>
				<small>Stored as secrets and never shown again</small>
			</div>
		</form>
	</section>
</div>

<style>
	.grid {
		align-items: start;
	}
	td {
		overflow-wrap: anywhere;
	}
	.end .quiet {
		margin: -0.2rem -0.8rem -0.2rem 0;
	}
	.actions {
		margin-top: 1rem;
	}
</style>
