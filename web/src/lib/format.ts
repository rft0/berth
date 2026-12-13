export function size(bytes: number): string {
	const mb = bytes / 2 ** 20;
	if (mb < 1024) return `${Math.round(mb)} MB`;
	const gb = mb / 1024;
	return `${gb < 10 ? gb.toFixed(1) : Math.round(gb)} GB`;
}

export function ago(unix: number): string {
	const s = Date.now() / 1000 - unix;
	const of = (n: number, unit: string) => `${Math.floor(n)} ${unit}${Math.floor(n) === 1 ? '' : 's'} ago`;
	if (s < 60) return 'just now';
	if (s < 3600) return of(s / 60, 'minute');
	if (s < 2 * 86400) return of(s / 3600, 'hour');
	return of(s / 86400, 'day');
}

export const percent = (n: number | null | undefined) => (n == null ? '…' : `${n > 0 && n < 10 ? n.toFixed(1) : Math.round(n)}%`);

/** Green runs, red needs attention, everything else is quiet. */
export function tone(state: string): string {
	if (state === 'running') return 'ok';
	return state === 'stopped' || state === 'not deployed' ? 'muted' : 'bad';
}

export const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
