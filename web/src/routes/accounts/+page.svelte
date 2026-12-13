<script lang="ts">
	import { fleet } from '#lib/fleet.svelte.js';
	import Head from '#lib/Head.svelte';
	import AddAccount from './AddAccount.svelte';
	import List from './List.svelte';
	import OwnPassword from './OwnPassword.svelte';

	let list = $state<List>();
	const title = $derived(fleet.me && !fleet.me.admin ? 'Your account' : 'Accounts');
</script>

<svelte:head><title>{title}, berth</title></svelte:head>

<Head {title} />

{#if fleet.me?.admin}
	<div class="grid main-side">
		<List bind:this={list} me={fleet.me.name} />
		<div>
			<AddAccount added={() => list?.load()} />
			<OwnPassword />
		</div>
	</div>
{:else if fleet.me}
	<div class="own"><OwnPassword /></div>
{/if}

<style>
	.own {
		max-width: 26rem;
	}
</style>
