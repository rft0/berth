<script lang="ts">
	import { changePassword } from '#lib/api.js';
	import { fleet } from '#lib/fleet.svelte.js';
	import { Task } from '#lib/task.svelte.js';
	import PasswordField from '#lib/PasswordField.svelte';
	import TaskStatus from '#lib/TaskStatus.svelte';

	let current = $state('');
	let next = $state('');
	let saved = $state(false);
	const task = new Task();

	async function save(ev: SubmitEvent) {
		ev.preventDefault();
		saved = false;
		saved = await task.run(() => changePassword(current, next));
		if (saved) current = next = '';
	}
</script>

<section class="panel">
	<header><h2>Your password</h2></header>
	<form class="body" onsubmit={save}>
		<!-- tells password managers which login this is -->
		<input type="text" value={fleet.me?.name} autocomplete="username" hidden readonly />
		<label class="label" for="current">Current password</label>
		<PasswordField id="current" bind:value={current} />
		<label class="label" for="next">New password, at least 12 characters</label>
		<PasswordField id="next" fresh bind:value={next} />
		<TaskStatus {task} />
		<div role="status">{#if saved}<p class="notice">Password changed. Other browsers are logged out.</p>{/if}</div>
		<div class="actions"><button class="button small" disabled={task.busy}>Change password</button></div>
	</form>
</section>

<style>
	input[hidden] + .label {
		margin-top: 0;
	}
	.actions {
		margin-top: 1rem;
	}
</style>
