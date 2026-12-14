import { SITE, type Page } from '#lib/pages.js';

const texts = import.meta.glob<string>('/content/*.md', { query: '?raw', import: 'default', eager: true });

/** The Markdown of a docs page. */
export const source = (page: Page) => texts[`/content/${page.slug}.md`].replaceAll('\r\n', '\n');

/** The same for reading outside the site: with its title and with full links. */
export const standalone = (page: Page) => `# ${page.title}\n\n${source(page).replaceAll('](/', `](${SITE}/`).trim()}\n`;

export const plain = (body: string) => new Response(body, { headers: { 'content-type': 'text/plain; charset=utf-8' } });
