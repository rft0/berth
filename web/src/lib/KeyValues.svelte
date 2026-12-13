<script lang="ts" module>
	export interface Row {
		id: number;
		key: string;
		value: string;
	}
	let last = 0;
	export const blank = (key = '', value = ''): Row => ({ id: ++last, key, value });

	/** The rows with a name, as the API wants them. */
	export const variables = (rows: Row[]) =>
		rows.filter((r) => r.key.trim()).map((r) => ({ key: r.key.trim(), value: r.value, secret: true }));
</script>

<script lang="ts">
	import { tick } from 'svelte';
	import X from '@lucide/svelte/icons/x';
	import { parse, type Pair } from './dotenv';

	/** Always ends with an empty row. Start with `[blank()]`. */
	let { rows = $bindable() }: { rows: Row[] } = $props();

	let list: HTMLElement;
	let problem = $state('');

	function grow() {
		const end = rows.at(-1);
		if (!end || (end.key.trim() && end.value)) rows.push(blank());
	}

	async function focus(index: number, field: 'key' | 'value' = 'key') {
		await tick();
		const at = list.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>('.' + field)[index];
		at?.focus();
		at?.setSelectionRange(at.value.length, at.value.length);
	}

	/** A pasted .env file, or a single KEY=value, becomes rows. Anything else is pasted as usual. */
	function pasteKey(ev: ClipboardEvent & { currentTarget: HTMLInputElement }, index: number) {
		const text = ev.clipboardData?.getData('text') ?? '';
		if (!/[=\n]/.test(text.trim())) return;
		ev.preventDefault();
		let pairs: Pair[];
		try {
			pairs = parse(text);
		} catch (e) {
			problem = `${(e as Error).message} Nothing was pasted.`;
			return;
		}
		problem = '';

		const { selectionStart, selectionEnd, value } = ev.currentTarget;
		let free = !rows[index].value && selectionStart === 0 && selectionEnd === value.length;
		if (free) rows[index].key = '';
		for (const pair of pairs) {
			const same = rows.find((r) => r.key.trim() === pair.key);
			if (same) same.value = pair.value;
			else if (free) {
				rows[index] = blank(pair.key, pair.value);
				free = false;
			} else rows.splice(++index, 0, blank(pair.key, pair.value));
		}
		const end = rows.at(-1)!;
		if (end.key || end.value) rows.push(blank());
		focus(rows.length - 1);
	}

	/** Copied secrets often end with a line break that does not belong to them. */
	function pasteValue(ev: ClipboardEvent & { currentTarget: HTMLTextAreaElement }) {
		const text = ev.clipboardData?.getData('text') ?? '';
		const clean = text.replace(/[\r\n]+$/, '');
		if (clean === text) return;
		ev.preventDefault();
		const field = ev.currentTarget;
		field.setRangeText(clean, field.selectionStart, field.selectionEnd, 'end');
		field.dispatchEvent(new Event('input', { bubbles: true }));
	}

	/** Typing KEY=value also works: what follows the equals sign moves to the value. */
	function typeKey(field: HTMLInputElement, index: number) {
		const at = field.value.indexOf('=');
		if (at < 0) return;
		const rest = field.value.slice(at + 1);
		rows[index].key = field.value = field.value.slice(0, at).trim();
		rows[index].value = rest + rows[index].value;
		if (rows[index].key) focus(index, 'value');
	}

	// Enter goes on to the next field, as it would otherwise send the form too early
	function keydownKey(ev: KeyboardEvent, index: number) {
		if (ev.isComposing || ev.key !== 'Enter') return;
		ev.preventDefault();
		if (rows[index].key.trim()) focus(index, 'value');
	}
	function keydownValue(ev: KeyboardEvent, index: number) {
		if (ev.isComposing || ev.key !== 'Enter' || ev.shiftKey) return;
		ev.preventDefault();
		// a variable may be empty on purpose
		if (index === rows.length - 1 && rows[index].key.trim()) rows.push(blank());
		focus(Math.min(index + 1, rows.length - 1));
	}

	function remove(index: number) {
		rows.splice(index, 1);
		grow();
		focus(Math.min(index, rows.length - 1));
	}
</script>

<div class="list" bind:this={list} oninput={grow}>
	{#each rows as row, i (row.id)}
		<div class="row">
			<input
				class="input code key"
				aria-label="Key {i + 1}"
				placeholder="KEY"
				autocomplete="off"
				autocapitalize="none"
				spellcheck="false"
				pattern="\s*[A-Za-z_][A-Za-z0-9_]*\s*"
				title="A name of letters, digits and _, not starting with a digit"
				required={row.value !== ''}
				bind:value={row.key}
				oninput={(ev) => typeKey(ev.currentTarget, i)}
				onpaste={(ev) => pasteKey(ev, i)}
				onkeydown={(ev) => keydownKey(ev, i)}
			/>
			<!-- a textarea, because keys and certificates have several lines -->
			<textarea
				class="input code value"
				aria-label="Value {i + 1}"
				placeholder="value"
				autocomplete="off"
				autocapitalize="none"
				spellcheck="false"
				rows={Math.min(row.value.split('\n').length, 8)}
				bind:value={row.value}
				onpaste={pasteValue}
				onkeydown={(ev) => keydownValue(ev, i)}
			></textarea>
			{#if i < rows.length - 1 || row.key || row.value}
				<button type="button" class="icon-button" aria-label="Remove {row.key || 'this row'}" onclick={() => remove(i)}>
					<X size={17} strokeWidth={1.75} aria-hidden="true" />
				</button>
			{/if}
		</div>
	{/each}
</div>
<p class="error" role="alert">{problem}</p>

<style>
	.list {
		display: grid;
		gap: 0.5rem;
	}
	.row {
		display: grid;
		grid-template-columns: minmax(0, 2fr) minmax(0, 3fr) 2rem;
		gap: 0.5rem;
		align-items: start;
	}
	.input {
		padding: 0.6rem 0.75rem;
	}
	.value {
		min-height: 0;
		resize: none;
		white-space: pre;
		scrollbar-width: none;
	}
	.icon-button {
		width: 2rem;
		height: 2.55rem;
	}
</style>
