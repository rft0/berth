import { error } from '@sveltejs/kit';
import { pages } from '#lib/pages.js';
import { render } from '#lib/server/markdown.js';
import { source } from '#lib/server/texts.js';

export const entries = () => pages.map((p, i) => ({ slug: i === 0 ? '' : p.slug }));

export function load({ params }) {
	const index = params.slug ? pages.findIndex((p) => p.slug === params.slug) : 0;
	if (index < 0 || params.slug === pages[0].slug) error(404, 'There is no such page.');
	const page = pages[index];
	return { page, previous: pages[index - 1], next: pages[index + 1], ...render(source(page)) };
}
