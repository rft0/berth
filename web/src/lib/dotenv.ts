// Reads .env files in the browser, by the same rules as internal/dotenv. Both run the cases in
// internal/dotenv/testdata/cases.json.

export interface Pair {
	key: string;
	value: string;
}

const ESCAPES: Record<string, string> = { '\\\\': '\\', '\\n': '\n', '\\r': '\r', '\\t': '\t', '\\"': '"', '\\$': '$' };

/** Throws an Error that names the line with the mistake. */
export function parse(text: string): Pair[] {
	const lines = text.replace(/^\ufeff/, '').replaceAll('\r\n', '\n').split('\n');
	const pairs: Pair[] = [];
	for (let i = 0; i < lines.length; i++) {
		const start = i + 1;
		const row = lines[i].trim().replace(/^export /, '').trim();
		if (!row || row.startsWith('#')) continue;
		const at = row.indexOf('=');
		const key = row.slice(0, at).trim();
		let value = row.slice(at + 1).trim();
		if (at < 0 || !key || /[ \t]/.test(key)) throw new Error(`Line ${start} is not KEY=value.`);

		const quote = value[0];
		if (quote === '"' || quote === "'") {
			value = value.slice(1);
			let end = closing(value, quote);
			while (end < 0) {
				if (++i >= lines.length) throw new Error(`The quote on line ${start} is never closed.`);
				value += '\n' + lines[i];
				end = closing(value, quote);
			}
			const tail = value.slice(end + 1).trim();
			if (tail && !tail.startsWith('#')) throw new Error(`There is text after the quote on line ${i + 1}.`);
			value = value.slice(0, end);
			if (quote === '"') value = value.replace(/\\[\\nrt"$]/g, (found) => ESCAPES[found]);
		} else if (value.startsWith('#')) {
			value = '';
		} else {
			value = value.replace(/[ \t]#.*$/, '').trim();
		}
		pairs.push({ key, value });
	}
	return pairs;
}

/** Finds the quote that ends s. Only double quotes can be escaped. */
function closing(s: string, quote: string): number {
	for (let i = 0; i < s.length; i++) {
		if (s[i] === '\\' && quote === '"') i++;
		else if (s[i] === quote) return i;
	}
	return -1;
}
