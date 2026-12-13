<script lang="ts">
	import { goto } from '$app/navigation';
	import { login } from '#lib/api.js';
	import AuthForm from '../AuthForm.svelte';

	async function submit(name: string, password: string) {
		await login(name, password);
		const next = new URLSearchParams(location.search).get('next') ?? '/';
		// only pages of this site
		await goto(/^\/(?![/\\])/.test(next) ? next : '/', { replace: true });
	}
</script>

<svelte:head><title>Log in to berth</title></svelte:head>

<AuthForm {submit} />
