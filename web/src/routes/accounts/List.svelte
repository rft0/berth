<script lang="ts">
	import { onMount } from 'svelte';
	import { call, type Account } from '#lib/api.js';
	import { ago } from '#lib/format.js';
	import { Task } from '#lib/task.svelte.js';
	import PasswordField from '#lib/PasswordField.svelte';
	import TaskStatus from '#lib/TaskStatus.svelte';

	let { me }: { me: string } = $props();

	let accounts = $state<Account[]>([]);
	/** The account whose password is being set or that is about to go. */
	let open = $state<{ name: string; action: 'password' | 'remove' }>();
	let password = $state('');
	const task = new Task();

	export async function load() {
		try {
			accounts = await call<Account[]>('account.list');
		} catch (e) {
			task.error = (e as Error).message;
		}
	}
	onMount(load);

	function show(name: string, action: 'password' | 'remove') {
		open = open?.name === name && open.action === action ? undefined : { name, action };
		password = task.error = '';
	}
	async function act(ev: SubmitEvent) {
		ev.preventDefault();
		if (!open) return;
		const { name, action } = open;
		if (await task.call('account.' + action, action === 'remove' ? { name } : { name, password })) open = undefined;
		if (action === 'remove') await load();
	}
</script>

<section class="panel">
	<header><h2>Who can log in</h2></header>
	<ul class="rows">
		{#each accounts as a (a.name)}
			<li>
				<div class="who">
					<b>{a.name}</b>
					<small>{a.admin ? 'Admin' : 'Member'}{a.name === me ? ', you' : `, added ${ago(a.created_at)}`}</small>
				</div>
				{#if a.name !== me}
					<div class="actions">
						<button class="button quiet" disabled={task.busy} aria-expanded={open?.name === a.name && open.action === 'password'} onclick={() => show(a.name, 'password')}>New password</button>
						<button class="button quiet" disabled={task.busy} aria-expanded={open?.name === a.name && open.action === 'remove'} onclick={() => show(a.name, 'remove')}>Remove</button>
					</div>
				{/if}
				{#if open?.name === a.name}
					<form onsubmit={act}>
						{#if open.action === 'password'}
							<label class="label" for="reset">New password for {a.name}, at least 12 characters</label>
							<PasswordField id="reset" fresh bind:value={password} />
							<small>{a.name} is logged out everywhere and needs the new one.</small>
						{:else}
							<p>{a.name} is logged out and cannot come back. Apps stay as they are.</p>
						{/if}
						<TaskStatus {task} />
						<div class="actions">
							<button class="button small" class:danger={open.action === 'remove'} disabled={task.busy}>{open.action === 'remove' ? `Remove ${a.name}` : 'Set password'}</button>
							<button type="button" class="button quiet" disabled={task.busy} onclick={() => (open = undefined)}>Cancel</button>
						</div>
					</form>
				{/if}
			</li>
		{/each}
	</ul>
	{#if !open && task.error}<div class="body"><TaskStatus {task} /></div>{/if}
</section>

<style>
	li {
		padding-block: 0.7rem;
	}
	.who {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	b {
		font-weight: 500;
	}
	li > .actions {
		gap: 0;
		margin-inline: -0.8rem;
	}
	form {
		flex-basis: 100%;
		max-width: 26rem;
		padding-bottom: 0.5rem;
	}
	form .label {
		margin-top: 0.25rem;
	}
	form small {
		margin-top: 0.4rem;
	}
	form .actions {
		margin-top: 0.9rem;
	}
	p {
		margin: 0.25rem 0 0;
	}
	.danger {
		color: var(--danger);
	}
</style>
