// Talks to the berth API. Calls answer with one JSON object per line: progress
// while the server works, then a result or an error.

export interface App {
	name: string;
	state: string;
	kind: 'image' | 'static' | '';
	domains: string[] | null;
	memory_used: number;
	memory_mb: number;
	cpus: number;
	port: number;
	worker: boolean;
	health: string;
	spa: boolean;
	deployment: number;
	deployed_at: number;
}

export interface Deployment {
	id: number;
	kind: 'image' | 'static';
	image: string;
	status: 'deploying' | 'active' | 'retired' | 'failed' | 'pruned';
	trigger: string;
	error: string;
	created_at: number;
}

/** A deployment in the list of all apps. */
export interface Event extends Deployment {
	app: string;
}

/** One line of a chart. A point is null when nothing was measured. */
export interface Series {
	points: (number | null)[];
	average: number | null;
	peak: number | null;
}

/** CPU in percent of the whole server, memory in bytes. */
export interface Now {
	cpu: number | null;
	mem: number;
}

export interface Usage {
	/** Unix time of the right end; every point covers `step` seconds. */
	to: number;
	step: number;
	cpu: Series;
	mem: Series;
	host: Now;
	apps: Record<string, Now>;
}

export interface Info {
	arch: string;
	docker: string;
	cpus: number;
	mem_total: number;
	mem_free: number;
	swap: number;
	disk_total: number;
	disk_free: number;
}

export interface Variable {
	key: string;
	value: string;
	secret: boolean;
}

export interface Volume {
	path: string;
	name: string;
}

/** Somebody who can log in. Only admins manage accounts and the web server. */
export interface Account {
	name: string;
	admin: boolean;
	created_at: number;
}

/** An error with a message for the user. `log` has the last lines the app printed. */
export class ApiError extends Error {
	constructor(
		message: string,
		readonly log = ''
	) {
		super(message);
	}
}

interface Options {
	/** Progress, one short sentence at a time. */
	onevent?: (text: string) => void;
	/** App output, in pieces that can end anywhere. */
	onoutput?: (text: string) => void;
	signal?: AbortSignal;
}

const UNREACHABLE = 'The server did not answer. Check your connection and try again.';
const CUT_OFF = 'The connection was lost. The server finishes what it started, so reload to see the result.';

/** Loads the page anew, so that nothing of the last login stays in memory or behind the back button. */
function leave(to: string): Promise<never> {
	location.replace(to);
	return new Promise(() => {}); // the page is going away: show no error on the way out
}

async function request(path: string, init: RequestInit): Promise<Response> {
	let res: Response;
	try {
		res = await fetch('/api/' + path, init);
	} catch (e) {
		if (init.signal?.aborted) throw e;
		throw new ApiError(UNREACHABLE);
	}
	if (res.ok) return res;
	const body = await res.json().catch(() => null);
	if (res.status === 401) {
		const next = location.pathname + location.search;
		return leave('/auth/login' + (next === '/' ? '' : '?next=' + encodeURIComponent(next)));
	}
	throw new ApiError(body?.error ? sentence(body.error) : UNREACHABLE);
}

export async function login(name: string, password: string): Promise<void> {
	await request('login', { method: 'POST', body: JSON.stringify({ name, password }) });
}

/** Who is logged in. */
export async function session(): Promise<Account> {
	return (await request('session', {})).json();
}

/** Changes your own password and logs you out everywhere else. */
export async function changePassword(current: string, next: string): Promise<void> {
	await request('password', { method: 'POST', body: JSON.stringify({ current, new: next }) });
}

export async function logout(): Promise<void> {
	await request('logout', { method: 'POST' });
	await leave('/auth/login');
}

/** CPU and memory of the last minutes, of the server or of one app. */
export async function usage(minutes: number, app = ''): Promise<Usage> {
	const res = await request('metrics?' + new URLSearchParams({ minutes: String(minutes), app }), {});
	return res.json();
}

const bytes = (base64: string) => Uint8Array.from(atob(base64), (c) => c.charCodeAt(0));

export async function call<T = null>(method: string, params: object = {}, options: Options = {}): Promise<T> {
	const res = await request('call/' + method, {
		method: 'POST',
		body: JSON.stringify(params),
		signal: options.signal
	});
	const reader = res.body!.pipeThrough(new TextDecoderStream()).getReader();
	const output = new TextDecoder();
	let rest = '';
	for (;;) {
		let part;
		try {
			part = await reader.read();
		} catch (e) {
			if (options.signal?.aborted) throw e;
			throw new ApiError(CUT_OFF);
		}
		if (part.done) throw new ApiError(CUT_OFF);
		const lines = (rest + part.value).split('\n');
		rest = lines.pop()!;
		for (const line of lines) {
			const frame = JSON.parse(line);
			switch (frame.type) {
				case 'event':
					options.onevent?.(frame.text);
					break;
				case 'output':
					options.onoutput?.(output.decode(bytes(frame.data), { stream: true }));
					break;
				case 'result':
					return frame.value as T;
				case 'error':
					throw new ApiError(sentence(frame.text), frame.data ? new TextDecoder().decode(bytes(frame.data)) : '');
			}
		}
	}
}

const sentence = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
