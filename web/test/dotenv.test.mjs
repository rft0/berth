import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { parse } from '../src/lib/dotenv.ts';

const cases = JSON.parse(readFileSync(new URL('../../internal/dotenv/testdata/cases.json', import.meta.url), 'utf8'));
for (const { name, text, want, error } of cases) {
	test(name, () => {
		if (error) assert.throws(() => parse(text), new RegExp(`line ${error}\\b`, 'i'));
		else assert.deepEqual(parse(text).map(({ key, value }) => [key, value]), want);
	});
}
