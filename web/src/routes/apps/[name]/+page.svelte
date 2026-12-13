<script lang="ts">
	import { page } from '$app/state';
	import Detail from './Detail.svelte';
</script>

<!-- the sidebar jumps from one app to the next: start afresh, or the forms keep the old values -->
{#key page.params.name}<Detail name={page.params.name!} />{/key}
