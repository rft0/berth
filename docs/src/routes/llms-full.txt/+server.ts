import { pages } from '#lib/pages.js';
import { plain, standalone } from '#lib/server/texts.js';

export const prerender = true;

/** All docs in one file, for AI tools. */
export const GET = () => plain(pages.map(standalone).join('\n---\n\n'));
