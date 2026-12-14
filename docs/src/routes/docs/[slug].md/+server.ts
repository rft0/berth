import { error } from '@sveltejs/kit';
import { pages } from '#lib/pages.js';
import { plain, standalone } from '#lib/server/texts.js';

export const prerender = true;

export const entries = () => pages.map(({ slug }) => ({ slug }));

/** A docs page as Markdown. */
export function GET({ params }) {
	const page = pages.find((p) => p.slug === params.slug);
	if (!page) error(404, 'There is no such page.');
	return plain(standalone(page));
}
