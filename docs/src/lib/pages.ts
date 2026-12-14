/** The docs in reading order. The text of each is in content/<slug>.md. */
export const pages = [
	{ slug: 'getting-started', title: 'Getting started', description: 'Install berth on a server and deploy your first app.' },
	{ slug: 'deploying', title: 'Deploying', description: 'Deploy a Dockerfile, a folder of files or a ready-made image, and go back.' },
	{ slug: 'dockerfiles', title: 'Dockerfile examples', description: 'Working Dockerfiles for Node, SvelteKit, Go and Python.' },
	{ slug: 'variables', title: 'Variables and secrets', description: 'Set environment variables and secrets, or import a .env file.' },
	{ slug: 'domains', title: 'Domains', description: 'Connect domains, set up DNS and change the Caddy config.' },
	{ slug: 'databases', title: 'Databases and volumes', description: 'Run Postgres or SQLite, keep files and make backups.' },
	{ slug: 'dashboard', title: 'Dashboard and accounts', description: 'Turn on the dashboard and give other people access.' },
	{ slug: 'commands', title: 'Commands', description: 'All berth commands at a glance.' },
	{ slug: 'troubleshooting', title: 'Troubleshooting', description: 'What to do when an app does not start or a domain does not work.' },
	{ slug: 'how-it-works', title: 'How it works', description: 'What runs on the server, how it is protected and what berth does not do.' }
] as const;

export type Page = (typeof pages)[number];

/** The first page is /docs/ itself. */
export const href = (slug: string) => (slug === pages[0].slug ? '/docs/' : `/docs/${slug}/`);

export const REPO = 'https://github.com/rft0/berth';
export const SITE = 'https://berth.rafet.dev';
export const INSTALL = `curl -fsSL ${SITE}/install.sh | sudo sh`;
