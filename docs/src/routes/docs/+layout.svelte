<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import Menu from '@lucide/svelte/icons/menu';
	import { href, pages } from '#lib/pages.js';

	let { children } = $props();
	let open = $state(false); // only matters on narrow screens

	const current = $derived(pages.find((p) => href(p.slug) === page.url.pathname));
	afterNavigate(() => (open = false));
</script>

<div class="wide shell">
	<div class="side">
		<button type="button" aria-expanded={open} aria-controls="pages" onclick={() => (open = !open)}>
			<Menu size={19} strokeWidth={1.75} aria-hidden="true" />
			{current?.title ?? 'All pages'}
		</button>
		<nav id="pages" class:open aria-label="Docs">
			{#each pages as p (p.slug)}
				<a href={href(p.slug)} aria-current={p === current ? 'page' : undefined}>{p.title}</a>
			{/each}
		</nav>
	</div>
	<div class="content">{@render children()}</div>
</div>

<style>
	.shell {
		display: grid;
		grid-template-columns: 13rem minmax(0, 1fr);
		gap: 3.5rem;
	}
	.side {
		position: sticky;
		top: 3.75rem;
		align-self: start;
		max-height: calc(100dvh - 3.75rem);
		overflow-y: auto;
		/* room for the selected item, whose background is wider than the text */
		margin-left: -0.75rem;
		padding: 2.25rem 0;
	}
	.content {
		padding: 2.5rem 0 5rem;
	}
	button {
		display: none;
	}
	nav {
		display: grid;
		gap: 0.125rem;
	}
	nav a {
		padding: 0.35rem 0.75rem;
		border-radius: 8px;
		color: var(--muted);
		text-decoration: none;
	}
	nav a:hover {
		color: var(--text);
	}
	nav a[aria-current] {
		background: var(--surface);
		color: var(--text);
	}
	nav a:focus-visible {
		outline-offset: -2px;
	}

	@media (max-width: 51.99rem) {
		.shell {
			display: block;
		}
		.side {
			z-index: 1;
			margin-inline: calc(-1 * var(--gutter));
			padding: 0 var(--gutter);
			border-bottom: 1px solid var(--line);
			background: var(--bg);
		}
		button {
			display: flex;
			align-items: center;
			gap: 0.6rem;
			width: 100%;
			padding: 0.75rem 0;
			border: 0;
			background: none;
			color: var(--text);
			font: inherit;
			cursor: pointer;
		}
		nav:not(.open) {
			display: none;
		}
		nav {
			margin-inline: -0.75rem;
			padding-bottom: 0.75rem;
		}
		nav a {
			padding-block: 0.55rem;
		}
		.content {
			padding-top: 1.75rem;
		}
	}
</style>
