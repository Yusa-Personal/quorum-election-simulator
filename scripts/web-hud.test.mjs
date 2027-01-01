import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

// Imported straight from the TypeScript source through Node's type stripping,
// as web-state.test.mjs does. hud.ts touches the DOM only inside the Hud class,
// so importing it needs no DOM. hud.ts imports i18n without an extension, which
// ts-resolve.mjs resolves; it must run first, so hud.ts is imported dynamically.
import './ts-resolve.mjs';

const { formatFactor } = await import('../web/src/ui/hud.ts');
const { zhHant } = await import('../web/src/i18n/zh-Hant.ts');

test('formatFactor keeps at most two decimals and no trailing zeros', () => {
  assert.equal(formatFactor(3.3000000000000003), '3.3');
  assert.equal(formatFactor(1.25), '1.25');
  assert.equal(formatFactor(1.236), '1.24');
  assert.equal(formatFactor(9), '9');
});

test('formatFactor leaves the presets and their election factors unchanged', () => {
  for (const scale of [1, 2, 3, 5, 10, 20]) {
    assert.equal(formatFactor(scale), String(scale));
    assert.equal(formatFactor(scale * 3), String(scale * 3));
  }
});

const source = (path) => readFileSync(new URL(`../web/src/${path}`, import.meta.url), 'utf8');

test('the HUD takes every text from the dictionaries: no Chinese in its template or in the CSS rules', () => {
  const withoutComments = (text) => text.replace(/\/\*[\s\S]*?\*\/|\/\/.*$/gm, '');
  for (const file of ['ui/hud.ts', 'style.css']) assert.doesNotMatch(withoutComments(source(file)), /\p{Script=Han}/u, file);
  assert.match(source('style.css'), /\.feed-list:empty::before \{\s*content: attr\(data-empty\);/);
});

test('every hud key of the dictionaries is used by the page', () => {
  const used = ['ui/hud.ts', 'protocols/shared.ts', 'protocols/raft.ts', 'protocols/bully.ts', 'protocols/neutral.ts'].map(source).join('\n');
  for (const key of Object.keys(zhHant).filter((k) => k.startsWith('hud.'))) assert.ok(used.includes(`"${key}"`), key);
});
