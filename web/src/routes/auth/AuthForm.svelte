<script lang="ts">
	import PasswordField from '#lib/PasswordField.svelte';

	interface Props {
		/** Logs in, then leaves the page. Throw an Error whose message the user can read. */
		submit: (name: string, password: string) => Promise<void>;
	}
	let { submit }: Props = $props();

	let name = $state('');
	let password = $state('');
	let busy = $state(false);
	let error = $state('');

	async function onsubmit(ev: SubmitEvent) {
		ev.preventDefault();
		if (busy) return;
		busy = true;
		error = '';
		try {
			await submit(name, password);
		} catch (e) {
			error = e instanceof Error ? e.message : 'Something went wrong. Try again in a moment.';
		} finally {
			busy = false;
		}
	}
</script>

<main>
	<!-- method="post" keeps the password out of the URL if the form is sent before the script has loaded -->
	<form method="post" {onsubmit}>
		<h1 class="visually-hidden">Log in</h1>

		<label class="label" for="username">Username</label>
		<input class="input" id="username" name="username" autocomplete="username" autocapitalize="none" spellcheck="false" required bind:value={name} />

		<label class="label" for="password">Password</label>
		<PasswordField id="password" bind:value={password} />

		<p class="error" role="alert">{error}</p>

		<button type="submit" class="button primary submit" aria-disabled={busy}>{busy ? 'Logging in' : 'Log in'}</button>
	</form>
</main>

<style>
	main {
		display: grid;
		place-items: center;
		min-height: 100dvh;
		padding: 2rem var(--gutter);
	}
	form {
		width: 100%;
		max-width: 22rem;
	}
	.submit {
		width: 100%;
		margin-top: 1.4rem;
	}
</style>
