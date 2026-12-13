<script lang="ts">
	import { tick } from 'svelte';
	import { call } from '#lib/api.js';

	let { name, deployment, active }: { name: string; deployment: number; active: number } = $props();

	let text = $state('');
	let error = $state('');
	let box = $state<HTMLElement>();

	// enough to scroll back through, without filling the memory of the browser
	const LIMIT = 500_000;

	async function add(piece: string) {
		// stay at the end, unless the reader scrolled up
		const follow = !box || box.scrollHeight - box.scrollTop - box.clientHeight < 40;
		text += piece;
		if (text.length > LIMIT) text = text.slice(text.indexOf('\n', text.length - LIMIT * 0.8) + 1);
		await tick();
		if (follow && box) box.scrollTop = box.scrollHeight;
	}

	$effect(() => {
		// a new version has its own logs, so start again when `active` changes
		const id = deployment || active;
		text = error = '';
		if (!id) {
			error = 'The app has not run yet.';
			return;
		}
		const abort = new AbortController();
		const params = { app: name, id: deployment, tail: 300, follow: !deployment };
		call('logs', params, { onoutput: add, signal: abort.signal }).catch((e) => {
			if (!abort.signal.aborted) error = e.message;
		});
		return () => abort.abort();
	});
</script>

<section class="panel">
	<header>
		<h2>{deployment ? `Output of failed deployment ${deployment}` : 'Live output'}</h2>
		{#if deployment}<a class="button quiet" href="?tab=logs">Show live output</a>{/if}
	</header>
	{#if text}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<pre class="code" aria-label="Output" tabindex="0" bind:this={box}>{text}</pre>
	{:else if !error}
		<div class="body muted">Nothing printed yet.</div>
	{/if}
	<p class="error" role="alert">{error}</p>
</section>

<style>
	.panel {
		margin-top: 1rem;
	}
	pre {
		height: calc(100dvh - 15rem);
		min-height: 16rem;
		padding: 0.9rem 1.25rem;
		border-top: 1px solid var(--line);
		border-radius: 0 0 11px 11px;
		background: var(--bg);
	}
	pre:focus-visible {
		outline: 2px solid transparent;
		box-shadow: var(--focus-ring);
	}
	.error:not(:empty) {
		margin: 0;
		padding: 0 1.25rem 1rem;
	}
</style>
