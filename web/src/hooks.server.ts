import { redirect } from '@sveltejs/kit';
import type { Handle } from '@sveltejs/kit/hooks';
import { building } from '$app/env';

/**
 * Only for `npm run dev`, as the built site has no server of its own: sends you to the login before
 * the page shows up, the way internal/web/web.go does it.
 */
export const handle: Handle = async ({ event, resolve }) => {
	if (!building && event.route.id && !event.route.id.startsWith('/auth/')) {
		const headers = { cookie: event.request.headers.get('cookie') ?? '' };
		const session = await fetch('http://127.0.0.1:7420/api/session', { headers }).catch(() => null);
		const next = event.url.pathname + event.url.search;
		if (session?.status === 401) redirect(303, '/auth/login' + (next === '/' ? '' : '?next=' + encodeURIComponent(next)));
	}
	const response = await resolve(event);
	// the back button would show a stored page even after logging out
	if (!building) response.headers.set('cache-control', 'no-store');
	return response;
};
