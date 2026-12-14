<script lang="ts">
	import '../app.css';
	import { page } from '$app/state';
	import { REPO } from '#lib/pages.js';

	let { children } = $props();

	const inDocs = $derived(page.url.pathname.startsWith('/docs/'));
</script>

<a class="button skip" href="#main">Skip to content</a>
<header>
	<div class="wide">
		<a class="name" href="/">berth</a>
		<nav aria-label="Main">
			<a href="/docs/" aria-current={inDocs ? 'true' : undefined}>Docs</a>
			<a href={REPO}>GitHub</a>
		</nav>
	</div>
</header>
<main id="main">{@render children()}</main>

<style>
	header {
		position: sticky;
		z-index: 2;
		top: 0;
		border-bottom: 1px solid var(--line);
		background: var(--bg);
	}
	.wide {
		display: flex;
		align-items: center;
		justify-content: space-between;
		height: 3.75rem;
	}
	.name {
		font-size: var(--step-1);
		font-weight: 600;
		letter-spacing: -0.01em;
		text-decoration: none;
	}
	nav {
		display: flex;
		gap: 1.5rem;
	}
	nav a {
		color: var(--muted);
		text-decoration: none;
	}
	nav a:is(:hover, [aria-current]) {
		color: var(--text);
	}
	.skip {
		position: fixed;
		z-index: 3;
		top: 0.5rem;
		left: 0.5rem;
	}
	.skip:not(:focus) {
		translate: 0 -200%;
	}
</style>
