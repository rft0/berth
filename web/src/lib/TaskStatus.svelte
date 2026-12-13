<script lang="ts">
	import type { Task } from './task.svelte';

	let { task }: { task: Task } = $props();
</script>

<div role="status">
	{#if task.busy}<p class="notice">{task.step || 'Working'}</p>{/if}
</div>
<div role="alert">
	{#if task.error}
		<p class="error">{task.error}</p>
		{#if task.log}<pre class="notice code">{task.log.trimEnd()}</pre>{/if}
	{/if}
</div>
