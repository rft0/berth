<script lang="ts">
	import { onMount } from 'svelte';
	import { call, type Event } from '#lib/api.js';
	import { fleet } from '#lib/fleet.svelte.js';
	import Activity from '#lib/Activity.svelte';
	import Head from '#lib/Head.svelte';

	let events = $state<Event[]>();
	onMount(async () => {
		try {
			events = await call<Event[]>('activity', { limit: 200 });
		} catch (e) {
			fleet.error = (e as Error).message;
		}
	});
</script>

<svelte:head><title>Activity, berth</title></svelte:head>

<Head title="Activity" />
{#if events}
	<section class="panel">
		{#if events.length}<Activity {events} />{:else}<p class="muted">Nothing was deployed yet.</p>{/if}
	</section>
{/if}

<style>
	.panel {
		padding-top: 0.3rem;
	}
	p {
		margin: 0;
		padding: 1rem 1.25rem;
	}
</style>
