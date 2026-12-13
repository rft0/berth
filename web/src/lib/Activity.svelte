<script lang="ts">
	import type { Event } from './api';
	import { ago } from './format';

	let { events, short = false }: { events: Event[]; short?: boolean } = $props();

	const RESULT = { deploying: 'Deploying', active: 'Current', retired: 'Replaced', failed: 'Failed', pruned: 'Replaced' };
	const version = (e: Event) => (e.kind === 'static' ? '' : e.image.slice(e.image.lastIndexOf(':') + 1));
</script>

{#if short}
	<ul class="rows">
		{#each events as e (e.id)}
			<li class="stretch">
				<div>
					<a class="stretched" href="/apps/{e.app}">{e.app}</a>
					<small>{ago(e.created_at)}, {e.trigger}</small>
				</div>
				<span class={{ bad: e.status === 'failed', muted: !['active', 'failed'].includes(e.status) }}>{RESULT[e.status]}</span>
			</li>
		{/each}
	</ul>
{:else}
	<table class="table">
		<thead>
			<tr><th>App</th><th>Result</th><th class="wide">Started by</th><th class="wide">Version</th><th class="end">When</th></tr>
		</thead>
		<tbody>
			{#each events as e (e.id)}
				<tr class="stretch">
					<td><a class="stretched" href="/apps/{e.app}">{e.app}</a></td>
					<td>
						<span class={{ bad: e.status === 'failed', muted: !['active', 'failed'].includes(e.status) }}>{RESULT[e.status]}</span>
						{#if e.error}<small>{e.error}</small>{/if}
					</td>
					<td class="wide muted">{e.trigger}</td>
					<td class="wide muted">{version(e)}</td>
					<td class="end muted">{ago(e.created_at)}</td>
				</tr>
			{/each}
		</tbody>
	</table>
{/if}

<style>
	.rows > * {
		flex-wrap: nowrap;
		padding-block: 0.6rem;
		font-size: 0.9375rem;
	}
	.rows div {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	a {
		font-weight: 500;
	}
</style>
