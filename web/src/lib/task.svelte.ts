import { ApiError, call } from './api';

/** One action at a time, with its progress and its error, ready to show. */
export class Task {
	busy = $state(false);
	step = $state('');
	error = $state('');
	log = $state('');

	/** Returns whether it worked. */
	async run(work: (onevent: (text: string) => void) => Promise<unknown>): Promise<boolean> {
		if (this.busy) return false;
		this.busy = true;
		this.step = this.error = this.log = '';
		try {
			await work((text) => (this.step = text));
			return true;
		} catch (e) {
			this.error = e instanceof Error ? e.message : String(e);
			this.log = e instanceof ApiError ? e.log : '';
			return false;
		} finally {
			this.busy = false;
			this.step = '';
		}
	}

	call(method: string, params: object): Promise<boolean> {
		return this.run((onevent) => call(method, params, { onevent }));
	}
}
