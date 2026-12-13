<script lang="ts">
	import { capital, tone } from './format';

	let { state }: { state: string } = $props();
</script>

<span class="status"><span class="dot {tone(state)}"></span>{capital(state)}</span>

<style>
	.status {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		white-space: nowrap;
	}
</style>
