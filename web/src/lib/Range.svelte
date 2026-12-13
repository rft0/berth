<script lang="ts">
	import { fleet } from './fleet.svelte';

	const RANGES = [
		{ minutes: 60, label: '1 hour' },
		{ minutes: 360, label: '6 hours' },
		{ minutes: 1440, label: '24 hours' }
	];
</script>

<div class="seg" role="group" aria-label="Time range of the charts">
	{#each RANGES as { minutes, label } (minutes)}
		<button type="button" aria-pressed={fleet.range === minutes} onclick={() => (fleet.range = minutes)}>{label}</button>
	{/each}
</div>

<style>
	.seg {
		margin-top: 1.25rem;
	}
</style>
