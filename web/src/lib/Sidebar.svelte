<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import Boxes from '@lucide/svelte/icons/boxes';
	import Globe from '@lucide/svelte/icons/globe';
	import History from '@lucide/svelte/icons/history';
	import LayoutDashboard from '@lucide/svelte/icons/layout-dashboard';
	import LogOut from '@lucide/svelte/icons/log-out';
	import Menu from '@lucide/svelte/icons/menu';
	import Server from '@lucide/svelte/icons/server';
	import Users from '@lucide/svelte/icons/users';
	import X from '@lucide/svelte/icons/x';
	import { logout } from './api';
	import { fleet } from './fleet.svelte';
	import { tone } from './format';

	// until the server says otherwise, so that nothing jumps for most people
	const admin = $derived(fleet.me?.admin ?? true);
	const links = $derived([
		{ href: '/', label: 'Overview', Icon: LayoutDashboard },
		{ href: '/apps', label: 'Apps', Icon: Boxes },
		{ href: '/activity', label: 'Activity', Icon: History },
		...(admin ? [{ href: '/caddy', label: 'Web server', Icon: Globe }] : []),
		{ href: '/server', label: 'Server', Icon: Server },
		{ href: '/accounts', label: admin ? 'Accounts' : 'Your account', Icon: Users }
	]);
	const path = $derived(page.url.pathname);
	// a section stays marked on its inner pages too
	const isCurrent = (href: string) =>
		path === href || (href !== '/' && path.startsWith(href + '/')) || (href === '/apps' && path === '/deploy');

	let open = $state(false); // only on phones, where the sidebar is a drawer
	afterNavigate(() => (open = false));

	async function leave() {
		try {
			await logout();
		} catch (e) {
			fleet.error = (e as Error).message;
		}
	}
</script>

<svelte:window onkeydown={(ev) => ev.key === 'Escape' && (open = false)} />

<div class="bar">
	<button type="button" class="icon-button" aria-label={open ? 'Close menu' : 'Open menu'} aria-expanded={open} aria-controls="sidebar" onclick={() => (open = !open)}>
		{#if open}<X size={21} strokeWidth={1.75} aria-hidden="true" />{:else}<Menu size={21} strokeWidth={1.75} aria-hidden="true" />{/if}
	</button>
	<a class="name" href="/">berth</a>
</div>
{#if open}<button type="button" class="backdrop" aria-label="Close menu" tabindex="-1" onclick={() => (open = false)}></button>{/if}

<aside id="sidebar" class:open>
	<a class="name" href="/"><span class="long">berth</span><span class="short" aria-hidden="true">b</span></a>

	<nav aria-label="Main">
		{#each links as { href, label, Icon } (href)}
			<a class="item" {href} aria-current={isCurrent(href) ? 'page' : undefined}>
				<Icon size={19} strokeWidth={1.75} aria-hidden="true" /><span class="text">{label}</span>
			</a>
		{/each}
	</nav>

	<nav class="apps" aria-label="Your apps">
		{#if fleet.apps?.length}
			<small>Your apps</small>
			{#each fleet.apps as app (app.name)}
				<a class="item" href="/apps/{app.name}" aria-current={path === '/apps/' + app.name ? 'page' : undefined}>
					<span class="dot {tone(app.state)}"></span><span class="app">{app.name}</span>
					<span class="visually-hidden">{app.state}</span>
				</a>
			{/each}
		{/if}
	</nav>

	<button type="button" class="item" onclick={leave}>
		<LogOut size={19} strokeWidth={1.75} aria-hidden="true" /><span class="text">Log out{fleet.me ? ` ${fleet.me.name}` : ''}</span>
	</button>
</aside>

<style>
	aside {
		position: sticky;
		z-index: 4;
		top: 0;
		display: flex;
		flex-direction: column;
		gap: 1.25rem;
		height: 100dvh;
		padding: 1.25rem 0.75rem 0.75rem;
		border-right: 1px solid var(--line);
		background: var(--bg);
	}
	.name {
		padding: 0 0.7rem;
		font-size: 1.375rem;
		font-weight: 600;
		letter-spacing: -0.01em;
		text-decoration: none;
	}
	.short,
	.bar,
	.backdrop {
		display: none;
	}
	nav {
		display: grid;
		gap: 2px;
	}
	.apps {
		flex: 1;
		align-content: start;
		min-height: 0;
		overflow-y: auto;
		scrollbar-width: thin;
	}
	.apps small {
		padding: 0.25rem 0.7rem;
	}
	.item {
		position: relative;
		display: flex;
		align-items: center;
		gap: 0.7rem;
		width: 100%;
		min-height: 2.25rem;
		padding: 0.35rem 0.7rem;
		border: 0;
		border-radius: 8px;
		background: none;
		color: var(--muted);
		font: inherit;
		font-size: 0.9375rem;
		text-align: left;
		text-decoration: none;
		cursor: pointer;
	}
	.item:hover {
		color: var(--text);
	}
	.item[aria-current='page'] {
		background: var(--surface);
		color: var(--text);
		font-weight: 500;
	}
	.item:focus-visible {
		outline-offset: -2px;
		border-radius: 8px;
	}
	.item :global(svg) {
		flex: none;
	}
	.apps .item {
		min-height: 2rem;
		padding-left: 0.95rem;
		gap: 0.95rem;
	}
	.app {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	/* on a narrow window only the icons stay, and the words become tooltips */
	@media (min-width: 27rem) and (max-width: 47.99rem) {
		aside {
			align-items: center;
			padding-inline: 0.5rem;
		}
		.name {
			padding: 0;
		}
		.long {
			position: absolute;
			clip-path: inset(50%);
		}
		.short {
			display: inline;
		}
		.apps {
			visibility: hidden;
		}
		.item {
			justify-content: center;
			width: 2.5rem;
			height: 2.5rem;
			padding: 0;
		}
		.text {
			position: absolute;
			left: calc(100% + 0.7rem);
			padding: 0.2rem 0.6rem;
			border: 1px solid var(--line-strong);
			border-radius: 6px;
			background: var(--raised);
			color: var(--text);
			font-size: var(--step--1);
			font-weight: 400;
			line-height: 1.5;
			white-space: nowrap;
			pointer-events: none;
			opacity: 0;
			transition: opacity 0.12s;
		}
		.text::before {
			content: '';
			position: absolute;
			top: 50%;
			left: -5px;
			width: 9px;
			height: 9px;
			border: 1px solid var(--line-strong);
			border-top: 0;
			border-right: 0;
			border-bottom-left-radius: 2px;
			background: var(--raised);
			translate: 0 -50%;
			rotate: 45deg;
		}
		.item:focus-visible .text {
			opacity: 1;
		}
		@media (hover: hover) {
			.item:hover .text {
				opacity: 1;
			}
		}
	}

	/* on a phone it is a drawer behind a menu button */
	@media (max-width: 26.99rem) {
		.bar {
			position: sticky;
			z-index: 5;
			top: 0;
			display: flex;
			align-items: center;
			padding: 0.5rem;
			border-bottom: 1px solid var(--line);
			background: var(--bg);
		}
		.bar .name {
			padding: 0 0.4rem;
		}
		aside {
			position: fixed;
			top: calc(3.5rem + 1px);
			left: 0;
			width: min(17rem, 85vw);
			height: calc(100dvh - 3.5rem - 1px);
			padding-top: 0.75rem;
			visibility: hidden;
			opacity: 0;
			transition: opacity 0.12s;
		}
		aside .name {
			display: none;
		}
		aside.open {
			visibility: visible;
			opacity: 1;
		}
		.item {
			min-height: 2.75rem;
		}
		.backdrop {
			position: fixed;
			z-index: 3;
			inset: 0;
			display: block;
			border: 0;
			background: rgb(0 0 0 / 0.55);
		}
	}
</style>
