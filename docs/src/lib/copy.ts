const icon = (paths: string) =>
	`<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${paths}</svg>`;

// Lucide "copy" and "check", as text because the docs pages are text too.
const COPY = icon('<rect width="14" height="14" x="8" y="8" rx="2" ry="2" /><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2" />');
const DONE = icon('<path d="M20 6 9 17l-5-5" />');

/** The button next to a block of code. app.css shows its label as a tooltip. */
export const COPY_BUTTON = `<button type="button" class="copy" aria-label="Copy">${COPY}</button>`;

/** Listens on a box with such buttons: copies the code next to the one that was clicked. */
export async function copyCode(event: MouseEvent) {
	const button = (event.target as Element).closest<HTMLButtonElement>('.copy');
	if (!button) return;
	const text = button.parentElement!.querySelector('code')!.textContent.trim();
	const copied = await navigator.clipboard.writeText(text).then(
		() => true,
		() => false
	);
	button.ariaLabel = copied ? 'Copied' : 'Copying failed';
	if (copied) button.innerHTML = DONE;
	setTimeout(() => {
		button.ariaLabel = 'Copy';
		button.innerHTML = COPY;
	}, 1500);
}
