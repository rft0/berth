import { call, session, usage, type Account, type App, type Info, type Usage } from './api';

/** What the sidebar and most pages show. The layout keeps it fresh. */
class Fleet {
	/** Who is logged in. It stays the same until the page loads anew. */
	me = $state<Account>();
	apps = $state<App[]>();
	info = $state<Info>();
	usage = $state<Usage>();
	/** Minutes that the charts cover, on every page. */
	range = $state(60);
	error = $state('');

	async load(): Promise<void> {
		const range = this.range;
		// on its own, so that the accounts still work while Docker does not; load() reports a lost connection
		if (!this.me) session().then((me) => (this.me = me), () => {});
		try {
			const [apps, info, measured] = await Promise.all([call<App[]>('list'), call<Info>('info'), usage(range)]);
			this.apps = apps;
			this.info = info;
			if (range === this.range) this.usage = measured;
			this.error = '';
		} catch (e) {
			this.error = (e as Error).message;
		}
	}
}

export const fleet = new Fleet();
