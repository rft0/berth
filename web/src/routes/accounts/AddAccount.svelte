<script lang="ts">
	import { Task } from '#lib/task.svelte.js';
	import PasswordField from '#lib/PasswordField.svelte';
	import TaskStatus from '#lib/TaskStatus.svelte';

	let { added }: { added: () => void } = $props();

	let name = $state('');
	let password = $state('');
	let admin = $state(false);
	const task = new Task();

	async function add(ev: SubmitEvent) {
		ev.preventDefault();
		if (!(await task.call('account.add', { name, password, admin }))) return;
		name = password = '';
		admin = false;
		added();
	}
</script>

<section class="panel">
	<header><h2>Add an account</h2></header>
	<form class="body" onsubmit={add}>
		<label class="label" for="name">Username</label>
		<input class="input" id="name" autocomplete="off" autocapitalize="none" spellcheck="false" maxlength="32" required bind:value={name} />
		<label class="label" for="password">Password, at least 12 characters</label>
		<PasswordField id="password" fresh bind:value={password} />
		<span class="label" id="type">Type</span>
		<div class="seg" role="group" aria-labelledby="type">
			<button type="button" aria-pressed={!admin} onclick={() => (admin = false)}>Member</button>
			<button type="button" aria-pressed={admin} onclick={() => (admin = true)}>Admin</button>
		</div>
		<small>{admin ? 'Can do everything, also manage accounts and the web server' : 'Can manage all apps, but not accounts or the web server'}</small>
		<TaskStatus {task} />
		<div class="actions"><button class="button small" disabled={task.busy}>Add account</button></div>
	</form>
</section>

<style>
	small {
		display: block;
		margin-top: 0.4rem;
	}
	.actions {
		margin-top: 1rem;
	}
</style>
