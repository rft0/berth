<script lang="ts">
	let { value, max, label }: { value: number; max: number; label: string } = $props();

	const share = $derived(max > 0 ? Math.min(value / max, 1) : 0);
</script>

<div class="meter" class:high={share >= 0.9} role="meter" aria-label={label} aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(share * 100)}>
	<div style:width="{share * 100}%"></div>
</div>

<style>
	.meter {
		height: 6px;
		border-radius: 3px;
		background: var(--usage-track);
		overflow: hidden;
	}
	.meter div {
		height: 100%;
		border-radius: 3px;
		background: var(--usage);
		transition: width 0.25s;
	}
	.meter.high {
		background: rgb(224 112 138 / 0.18);
	}
	.meter.high div {
		background: var(--usage-high);
	}
</style>
