<script lang="ts">
	import { page } from '$app/state';
	import { SITE } from '#lib/pages.js';

	let { title, description }: { title: string; description: string } = $props();

	const url = $derived(SITE + page.url.pathname);
</script>

<!-- For search engines, and for the preview when somebody shares a link. -->
<svelte:head>
	<title>{title}</title>
	<meta name="description" content={description} />
	<link rel="canonical" href={url} />
	<meta property="og:type" content="website" />
	<meta property="og:site_name" content="berth" />
	<meta property="og:title" content={title} />
	<meta property="og:description" content={description} />
	<meta property="og:url" content={url} />
	<meta property="og:image" content="{SITE}/preview.png" />
	<meta property="og:image:width" content="1200" />
	<meta property="og:image:height" content="630" />
	<meta property="og:image:alt" content="berth: many apps on one small server" />
	<meta name="twitter:card" content="summary_large_image" />
</svelte:head>
