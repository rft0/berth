<script lang="ts">
	import { page } from '$app/state';
</script>

<svelte:head><title>Page not found – berth</title></svelte:head>

<div class="wide">
	<h1>{page.status === 404 ? 'This page does not exist' : 'This page could not be loaded'}</h1>
	<div class="actions">
		<a class="button" href="/docs/">Open the docs</a>
		<a class="button quiet" href="/">Home</a>
	</div>
</div>

<style>
	.wide {
		padding-block: 5rem;
	}
	.actions {
		margin-top: 1.5rem;
	}
</style>
