<script lang="ts">
	import { call, type Event } from '#lib/api.js';
	import { fleet } from '#lib/fleet.svelte.js';
	import { percent, size, tone } from '#lib/format.js';
	import Activity from '#lib/Activity.svelte';
	import AppTable from '#lib/AppTable.svelte';
	import Chart from '#lib/Chart.svelte';
	import Head from '#lib/Head.svelte';
	import Meter from '#lib/Meter.svelte';
	import Range from '#lib/Range.svelte';
	import Tile from '#lib/Tile.svelte';

	let events = $state<Event[]>();
	$effect(() => {
		void fleet.apps; // a refresh of the apps may bring new deployments
		call<Event[]>('activity', { limit: 7 }).then(
			(list) => (events = list),
			(e) => (fleet.error = e.message)
		);
	});

	const running = $derived(fleet.apps?.filter((a) => a.state === 'running').length ?? 0);
	const broken = $derived(fleet.apps?.filter((a) => tone(a.state) === 'bad') ?? []);
	// what needs a look first, then the biggest
	const apps = $derived(
		fleet.apps?.toSorted((a, b) => Number(tone(b.state) === 'bad') - Number(tone(a.state) === 'bad') || b.memory_used - a.memory_used)
	);
</script>

<svelte:head><title>Overview, berth</title></svelte:head>

<Head title="Overview"><a class="button primary small" href="/deploy">Deploy an image</a></Head>

{#if fleet.info && fleet.usage && fleet.apps}
	{@const info = fleet.info}
	{@const used = info.mem_total - info.mem_free}
	{@const disk = info.disk_total - info.disk_free}
	<div class="grid tiles">
		<Tile label="Apps running" value="{running} of {fleet.apps.length}">
			{#if broken.length}
				<small class="bad">{broken.length === 1 ? `${broken[0].name} needs` : `${broken.length} apps need`} attention</small>
			{:else}
				<small>Nothing needs attention</small>
			{/if}
		</Tile>
		<Tile label="Processor" value={percent(fleet.usage.host.cpu)}>
			<Meter value={fleet.usage.host.cpu ?? 0} max={100} label="Processor use" />
			<small>{info.cpus} {info.cpus === 1 ? 'core' : 'cores'}</small>
		</Tile>
		<Tile label="Memory" value={size(used)}>
			<Meter value={used} max={info.mem_total} label="Memory use" />
			<small>{size(info.mem_free)} free of {size(info.mem_total)}</small>
		</Tile>
		<Tile label="Disk" value={size(disk)}>
			<Meter value={disk} max={info.disk_total} label="Disk use" />
			<small>{size(info.disk_free)} free of {size(info.disk_total)}</small>
		</Tile>
	</div>

	{#if apps?.length}
		<Range />
		<div class="grid halves">
			<Chart title="Processor" series={fleet.usage.cpu} to={fleet.usage.to} step={fleet.usage.step} max={100} format={percent} />
			<Chart title="Memory" series={fleet.usage.mem} to={fleet.usage.to} step={fleet.usage.step} max={info.mem_total} format={size} />
		</div>

		<div class="grid main-side">
			<section class="panel">
				<header><h2>Apps</h2><a class="button quiet" href="/apps">Show all</a></header>
				<AppTable apps={apps.slice(0, 7)} />
			</section>
			<section class="panel">
				<header><h2>Recent activity</h2><a class="button quiet" href="/activity">Show all</a></header>
				{#if events}<Activity {events} short />{/if}
			</section>
		</div>
	{:else}
		<section class="panel first">
			<header><h2>Deploy your first app</h2></header>
			<div class="body">
				In a project folder on your PC, run:
				<pre class="notice code">berth deploy my-app --domain my-app.example.com</pre>
			</div>
		</section>
	{/if}
{/if}

<style>
	.first {
		margin-top: 1rem;
	}
	header .quiet {
		margin-right: -0.8rem;
	}
</style>
