<script lang="ts">
	import type { Series } from './api';

	interface Props {
		title: string;
		series: Series;
		/** Unix time of the right end, and the seconds per point. */
		to: number;
		step: number;
		/** The top of the scale. Without it, the scale fits the highest point. */
		max?: number;
		format: (value: number) => string;
	}
	let { title, series, to, step, max, format }: Props = $props();

	const HEIGHT = 190;
	const PAD = { top: 10, right: 12, bottom: 24, left: 58 };

	let width = $state(0);
	let chosen = $state<number>();

	const count = $derived(series.points.length);
	const from = $derived(to - count * step);
	const high = $derived(Math.max(0, ...series.points.map((v) => v ?? 0)));
	const top = $derived(max ?? nice(high));
	const right = $derived(width - PAD.right);

	const x = $derived((i: number) => PAD.left + ((i + 0.5) / count) * (right - PAD.left));
	const y = $derived((v: number) => HEIGHT - PAD.bottom - (Math.min(v, top) / top) * (HEIGHT - PAD.top - PAD.bottom));

	/** 1, 2 or 5 and zeros, at or above the value. */
	function nice(v: number): number {
		const base = 10 ** Math.floor(Math.log10(Math.max(v, 1)));
		return [1, 2, 5, 10].map((n) => n * base).find((n) => n >= v)!;
	}

	// a line stops where nothing was measured
	const lines = $derived.by(() => {
		const out: number[][] = [];
		let open = false;
		series.points.forEach((v, i) => {
			if (v === null) open = false;
			else if (open) out[out.length - 1].push(i);
			else {
				out.push([i]);
				open = true;
			}
		});
		return out;
	});
	const path = (line: number[]) => line.map((i, n) => `${n ? 'L' : 'M'}${x(i).toFixed(1)} ${y(series.points[i]!).toFixed(1)}`).join('') + (line.length === 1 ? 'h0' : '');
	const area = (line: number[]) => `${path(line)}V${y(0)}H${x(line[0]).toFixed(1)}Z`;
	const last = $derived(lines.at(-1)?.at(-1));

	const clock = (unix: number) => new Date(unix * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
	const times = $derived.by(() => {
		const span = to - from;
		const gap = span <= 3600 ? 900 : span <= 6 * 3600 ? 5400 : 6 * 3600;
		const offset = new Date(to * 1000).getTimezoneOffset() * 60;
		const out = [];
		for (let t = Math.ceil((from - offset) / gap) * gap + offset; t < to; t += gap) {
			const at = PAD.left + ((t - from) / span) * (right - PAD.left);
			if (at > PAD.left + 16 && at < right - 16) out.push({ t, at });
		}
		return out;
	});

	function nearest(at: number, direction = 0): number | undefined {
		let best: number | undefined;
		series.points.forEach((v, i) => {
			if (v === null || (direction && Math.sign(i - at) !== direction)) return;
			if (best === undefined || Math.abs(i - at) < Math.abs(best - at)) best = i;
		});
		return best;
	}
	function point(ev: PointerEvent) {
		const box = (ev.currentTarget as Element).getBoundingClientRect();
		chosen = nearest(((ev.clientX - box.left - PAD.left) / (right - PAD.left)) * count - 0.5);
	}
	function key(ev: KeyboardEvent) {
		const direction = ev.key === 'ArrowLeft' ? -1 : ev.key === 'ArrowRight' ? 1 : 0;
		if (ev.key === 'Escape') chosen = undefined;
		if (!direction) return;
		ev.preventDefault();
		chosen = nearest(chosen ?? count, direction) ?? chosen;
	}
</script>

<section class="panel">
	<header>
		<h2>{title}</h2>
		{#if series.average !== null && series.peak !== null}
			<small>{format(series.average)} average, {format(series.peak)} peak</small>
		{/if}
	</header>
	<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
	<div
		class="plot"
		role="group"
		tabindex="0"
		aria-label="{title} over time. Use the left and right arrow keys to read the values."
		bind:clientWidth={width}
		onpointermove={point}
		onpointerdown={point}
		onpointerleave={() => (chosen = undefined)}
		onfocusout={() => (chosen = undefined)}
		onkeydown={key}
	>
		{#if width}
			<svg {width} height={HEIGHT} aria-hidden="true">
				{#each [0, top / 2, top] as tick (tick)}
					<line class="grid-line" x1={PAD.left} x2={right} y1={y(tick)} y2={y(tick)} />
					<text x={PAD.left - 8} y={y(tick)} dy="0.32em" text-anchor="end">{format(tick)}</text>
				{/each}
				{#each times as { t, at } (t)}
					<text x={at} y={HEIGHT - 6} text-anchor="middle">{clock(t)}</text>
				{/each}
				{#each lines as line (line[0])}
					<path class="area" d={area(line)} />
					<path class="line" d={path(line)} />
				{/each}
				{#if chosen !== undefined && series.points[chosen] != null}
					<line class="cross" x1={x(chosen)} x2={x(chosen)} y1={PAD.top} y2={HEIGHT - PAD.bottom} />
					<circle cx={x(chosen)} cy={y(series.points[chosen]!)} r="5" />
				{:else if last !== undefined}
					<circle cx={x(last)} cy={y(series.points[last]!)} r="5" />
				{/if}
			</svg>
		{/if}
		{#if last === undefined}<p class="muted"><span>Nothing was measured in this time.</span></p>{/if}
		<div class="readout" aria-live="polite">
			{#if chosen !== undefined && series.points[chosen] != null}
				<div class="bubble" class:left={x(chosen) > width / 2} style:left="{x(chosen)}px">
					<strong>{format(series.points[chosen]!)}</strong>
					<small>{clock(from + chosen * step)}</small>
				</div>
			{/if}
		</div>
	</div>
</section>

<style>
	.plot {
		position: relative;
		height: 190px;
		margin-bottom: 0.6rem;
		border-radius: 8px;
		touch-action: pan-y;
	}
	.plot:focus-visible {
		outline: 2px solid transparent;
		box-shadow: var(--focus-ring);
	}
	svg {
		display: block;
	}
	text {
		fill: var(--muted);
		font-size: 0.75rem;
		font-variant-numeric: tabular-nums;
	}
	.grid-line {
		stroke: var(--line);
	}
	.line {
		fill: none;
		stroke: var(--usage);
		stroke-width: 2;
		stroke-linecap: round;
		stroke-linejoin: round;
	}
	.area {
		fill: var(--usage);
		opacity: 0.1;
	}
	circle {
		fill: var(--usage);
		stroke: var(--panel);
		stroke-width: 2;
	}
	.cross {
		stroke: var(--line-hover);
	}
	p {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		margin: 0;
		font-size: var(--step--1);
	}
	p span {
		padding: 0.2rem 0.6rem;
		background: var(--panel);
	}
	.bubble {
		position: absolute;
		top: 0.5rem;
		display: flex;
		gap: 0.6rem;
		align-items: baseline;
		margin-left: 0.6rem;
		padding: 0.2rem 0.6rem;
		border: 1px solid var(--line-strong);
		border-radius: 6px;
		background: var(--raised);
		font-size: var(--step--1);
		white-space: nowrap;
		pointer-events: none;
	}
	.bubble.left {
		margin-left: -0.6rem;
		translate: -100% 0;
	}
	strong {
		font-weight: 600;
	}
</style>
