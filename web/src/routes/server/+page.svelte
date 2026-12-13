<script lang="ts">
	import { fleet } from '#lib/fleet.svelte.js';
	import { percent, size } from '#lib/format.js';
	import Chart from '#lib/Chart.svelte';
	import Head from '#lib/Head.svelte';
	import Meter from '#lib/Meter.svelte';
	import Range from '#lib/Range.svelte';
</script>

<svelte:head><title>Server, berth</title></svelte:head>

<Head title="Server" />

{#if fleet.info && fleet.usage}
	{@const info = fleet.info}
	{@const used = info.mem_total - info.mem_free}
	{@const disk = info.disk_total - info.disk_free}
	<div class="grid halves">
		<section class="panel">
			<header><h2>In use</h2></header>
			<ul class="rows">
				<li>
					Processor <span class="muted">{percent(fleet.usage.host.cpu)}</span>
					<div class="full"><Meter value={fleet.usage.host.cpu ?? 0} max={100} label="Processor use" /></div>
				</li>
				<li>
					Memory <span class="muted">{size(used)} of {size(info.mem_total)}</span>
					<div class="full"><Meter value={used} max={info.mem_total} label="Memory use" /></div>
				</li>
				<li>
					Disk <span class="muted">{size(disk)} of {size(info.disk_total)}</span>
					<div class="full"><Meter value={disk} max={info.disk_total} label="Disk use" /></div>
				</li>
			</ul>
		</section>
		<section class="panel">
			<header><h2>Machine</h2></header>
			<ul class="rows">
				<li>Cores <span class="muted">{info.cpus}</span></li>
				<li>Type <span class="muted">{info.arch}</span></li>
				<li>Swap <span class="muted">{info.swap ? size(info.swap) : 'None. 1 to 2 GB prevents crashes when memory runs out'}</span></li>
				<li>Docker <span class="muted">{info.docker}</span></li>
			</ul>
		</section>
	</div>

	<Range />
	<div class="grid halves">
		<Chart title="Processor" series={fleet.usage.cpu} to={fleet.usage.to} step={fleet.usage.step} max={100} format={percent} />
		<Chart title="Memory" series={fleet.usage.mem} to={fleet.usage.to} step={fleet.usage.step} max={info.mem_total} format={size} />
	</div>
{/if}

<style>
	.rows > * {
		padding-block: 0.7rem;
	}
	.full {
		flex-basis: 100%;
	}
</style>
