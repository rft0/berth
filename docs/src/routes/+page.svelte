<script lang="ts">
	import { INSTALL, REPO } from '#lib/pages.js';
	import { COPY_BUTTON, copyCode } from '#lib/copy.js';
	import Meta from '#lib/Meta.svelte';
	import dashboard from '#lib/dashboard.png';

	const facts = [
		{
			title: 'Nothing extra in your project',
			text: 'There is no config file. Settings live on the server, berth remembers them, and you change them with commands.',
			href: '/docs/deploying/#settings'
		},
		{
			title: 'No downtime',
			text: 'Traffic moves only after the new version answers. If it does not, the old one stays online and you see what went wrong.',
			href: '/docs/deploying/'
		},
		{
			title: 'One command to go back',
			text: 'The last three versions of every app stay on the server, so a bad release is undone in seconds.',
			href: '/docs/deploying/#go-back'
		},
		{
			title: 'Builds run on your PC',
			text: 'A build never takes memory from the apps that are online.',
			href: '/docs/how-it-works/'
		},
		{
			title: 'Databases next to your apps',
			text: 'Run Postgres or Redis as one more app. Your other apps reach it by name, and the internet does not.',
			href: '/docs/databases/'
		},
		{
			title: 'Accounts instead of root passwords',
			text: 'Give other people their own login. They can deploy from their PC without ever getting into the server.',
			href: '/docs/dashboard/#accounts'
		}
	];
</script>

<Meta
	title="berth – many apps on one small server"
	description="Deploy your projects to your own server with one command, each on its own domain with HTTPS. Made for servers with little memory."
/>

<section class="wide hero">
	<div>
		<h1 class="display">Many apps on one small server</h1>
		<p class="lead">
			berth deploys your projects to your own server with one command, and gives each one a domain with HTTPS.
		</p>
		<div class="actions">
			<a class="button primary" href="/docs/">Get started</a>
			<a class="button" href={REPO}>Source on GitHub</a>
		</div>
	</div>
	<pre class="terminal" aria-label="Example of a deployment"><code><b>berth deploy blog --domain blog.example.com</b>
→ Uploaded 24.8 MB (6.2 MB/s)
→ Created app blog
→ Starting container
→ Waiting for the app to answer on port 3000
→ Deployment 1 is live
✓ blog is live (deployment 1)
https://blog.example.com</code></pre>
</section>

<section class="wide install">
	<h2>Install it on a Debian or Ubuntu server</h2>
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div class="block" onclick={copyCode}>
		<pre><code>{INSTALL}</code></pre>
		{@html COPY_BUTTON}
	</div>
</section>

<section class="wide picture">
	<div class="words">
		<h2>See what every app is doing</h2>
		<p>
			The dashboard shows memory and processor use, live logs and every deployment. It takes about 15 to 20 MB of
			memory, and you can leave it off.
		</p>
	</div>
	<img src={dashboard} width="2560" height="1500" alt="The berth dashboard with charts of the server and a list of apps" />
</section>

<section class="wide facts">
	{#each facts as f (f.title)}
		<div>
			<h2><a href={f.href}>{f.title}</a></h2>
			<p>{f.text}</p>
		</div>
	{/each}
</section>

<style>
	section {
		margin-top: 5.5rem;
	}
	h2 {
		margin: 0;
		font-size: var(--step-1);
		line-height: 1.3;
	}
	p {
		margin: 0;
		color: var(--muted);
	}

	.hero {
		display: grid;
		grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr);
		align-items: center;
		gap: 3rem 4rem;
		margin-top: clamp(3rem, 9vh, 6rem);
	}
	.lead {
		max-width: 32rem;
		margin: 1.5rem 0 2rem;
		font-size: var(--step-1);
		line-height: 1.5;
	}
	.terminal {
		margin: 0;
		padding: 1.5rem;
		border: 1px solid var(--line);
		border-radius: 14px;
		background: var(--surface);
		color: var(--muted);
		font-size: 0.9375rem;
		line-height: 1.8;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
	.terminal b {
		color: var(--text);
		font-weight: 600;
	}

	.install .block {
		margin-top: 1rem;
	}

	.words {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
		gap: 0.5rem 4rem;
		margin-bottom: 2rem;
	}
	img {
		display: block;
		width: 100%;
		height: auto;
		border: 1px solid var(--line);
		border-radius: 14px;
	}

	.facts {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		column-gap: 4rem;
		padding-bottom: 6rem;
	}
	.facts > div {
		padding: 1.5rem 0;
		border-top: 1px solid var(--line);
	}
	.facts h2 {
		font-family: var(--sans);
		font-size: 1.0625rem;
	}
	.facts a {
		text-decoration: none;
	}
	.facts a:hover {
		text-decoration: underline;
	}
	.facts p {
		margin-top: 0.35rem;
	}

	@media (max-width: 55.99rem) {
		.hero,
		.words,
		.facts {
			grid-template-columns: minmax(0, 1fr);
		}
		section {
			margin-top: 4rem;
		}
	}
</style>
