import { Marked } from 'marked';
import { COPY_BUTTON } from '#lib/copy.js';

const escape = (s: string) =>
	s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!);

export interface Heading {
	id: string;
	text: string;
}

/** Turns a docs page into HTML and lists its sections. */
export function render(source: string): { html: string; headings: Heading[] } {
	const headings: Heading[] = [];
	const marked = new Marked({
		renderer: {
			heading({ tokens, depth, text }) {
				const id = text.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
				if (depth === 2) headings.push({ id, text });
				return `<h${depth} id="${id}"><a href="#${id}">${this.parser.parseInline(tokens)}</a></h${depth}>\n`;
			},
			code({ text, lang }) {
				// "text" is something to read, the rest is something to use.
				const copy = lang === 'text' ? '' : COPY_BUTTON;
				return `<div class="block"><pre><code>${escape(text)}</code></pre>${copy}</div>\n`;
			},
			table(token) {
				const cell = (tag: string, c: (typeof token.header)[number]) => `<${tag}>${this.parser.parseInline(c.tokens)}</${tag}>`;
				const row = (tag: string, cells: typeof token.header) => `<tr>${cells.map((c) => cell(tag, c)).join('')}</tr>`;
				// A header without any words would only be an empty line.
				const bare = token.header.slice(1).every((c) => !c.text);
				const head = bare ? '' : `<thead>${row('th', token.header)}</thead>`;
				return `<div class="scroll"><table>${head}<tbody>${token.rows.map((r) => row('td', r)).join('')}</tbody></table></div>\n`;
			}
		}
	});
	return { html: marked.parse(source, { async: false }), headings };
}
