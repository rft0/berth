<script lang="ts">
	import { href } from '#lib/pages.js';
	import { copyCode } from '#lib/copy.js';
	import Meta from '#lib/Meta.svelte';

	let { data } = $props();
</script>

<Meta title="{data.page.title} – berth" description={data.page.description} />

<div class="columns">
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
	<article class="prose" onclick={copyCode}>
		<h1>{data.page.title}</h1>
		{@html data.html}
		<nav class="turn" aria-label="Previous and next page">
			{#if data.previous}<a href={href(data.previous.slug)}><small>Previous</small>{data.previous.title}</a>{/if}
			{#if data.next}<a class="next" href={href(data.next.slug)}><small>Next</small>{data.next.title}</a>{/if}
		</nav>
	</article>
	<nav class="contents" aria-label="On this page">
		{#each data.headings as h (h.id)}<a href="#{h.id}">{h.text}</a>{/each}
	</nav>
</div>

<style>
	.columns {
		display: grid;
		grid-template-columns: minmax(0, 44rem);
		gap: 4rem;
	}
	.contents {
		display: none;
	}
	@media (min-width: 72rem) {
		.columns {
			grid-template-columns: minmax(0, 44rem) 11rem;
		}
		.contents {
			position: sticky;
			top: 5.5rem;
			display: grid;
			gap: 0.5rem;
			align-self: start;
			padding-left: 1rem;
			border-left: 1px solid var(--line);
			font-size: var(--step--1);
			line-height: 1.4;
		}
		.contents a {
			color: var(--muted);
			text-decoration: none;
		}
		.contents a:hover {
			color: var(--text);
		}
	}
	.turn {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 1rem;
		margin-top: 3.5rem;
		padding-top: 1.25rem;
		border-top: 1px solid var(--line);
	}
	.turn a {
		text-decoration: none;
		font-weight: 600;
	}
	.turn a:hover {
		text-decoration: underline;
	}
	.turn small {
		display: block;
		font-weight: 400;
	}
	.next {
		margin-left: auto;
		text-align: right;
	}
</style>
