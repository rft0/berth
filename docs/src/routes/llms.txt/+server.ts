import { pages, REPO, SITE } from '#lib/pages.js';
import { plain } from '#lib/server/texts.js';

export const prerender = true;

/** A summary for AI tools, with links to the Markdown of every page. See llmstxt.org. */
export const GET = () =>
	plain(`# berth

> berth is a command line tool that deploys projects to your own Debian or Ubuntu server. Each app gets its own domain with HTTPS. It is made for many apps on one small server.

- \`berth deploy blog --domain blog.example.com\` builds the Dockerfile in the current folder on the PC, uploads the image and moves the traffic once the new version answers.
- There is no config file in the project. Settings are options of the commands, and the server remembers them.
- Apps run in Docker, behind Caddy. Static sites need no container: \`berth deploy docs --static --dir build --domain docs.example.com\`.

## Docs

${pages.map((p) => `- [${p.title}](${SITE}/docs/${p.slug}.md): ${p.description}`).join('\n')}

## Optional

- [All docs in one file](${SITE}/llms-full.txt)
- [Source code](${REPO})
`);
