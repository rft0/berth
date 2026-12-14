import { SITE } from '#lib/pages.js';
import { plain } from '#lib/server/texts.js';

export const prerender = true;

export const GET = () => plain(`User-agent: *\nAllow: /\n\nSitemap: ${SITE}/sitemap.xml\n`);
