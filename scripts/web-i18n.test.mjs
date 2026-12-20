import { test } from 'node:test';
import assert from 'node:assert/strict';

// Imported straight from the TypeScript source through Node's type stripping,
// as web-hud.test.mjs does. index.ts imports zh-Hant without an extension,
// which ts-resolve.mjs resolves, so it is imported dynamically after it.
import './ts-resolve.mjs';
import { zhHant } from '../web/src/i18n/zh-Hant.ts';

const { t } = await import('../web/src/i18n/index.ts');

const SAMPLE = { n: 5, id: 2, term: 3, member: 1, peer: 4, votes: 3, x: 3, error: 'boom' };

test('every zh-Hant entry is non-empty text', () => {
  const keys = Object.keys(zhHant);
  assert.ok(keys.length > 0);
  for (const key of keys) {
    const entry = zhHant[key];
    const text = typeof entry === 'function' ? entry(SAMPLE) : entry;
    assert.equal(typeof text, 'string', key);
    assert.notEqual(text.trim(), '', key);
  }
});

test('keys are flat and stable: dotted lower camel case words', () => {
  for (const key of Object.keys(zhHant)) assert.match(key, /^[a-z][A-Za-z]*(\.[a-z][A-Za-z]*)+$/, key);
});

test('t returns the dictionary entry', () => {
  for (const key of Object.keys(zhHant)) {
    assert.equal(t(key), zhHant[key], key);
  }
});

test('t fills placeholders once and leaves unknown ones', () => {
  assert.equal(t('log.becameLeader', { member: 2, votes: 3 }), '成員 2 以 3 票當選隊長');
  assert.equal(t('hud.votes', { n: 0 }), '0 票');
  assert.equal(t('log.connectFailed', { error: '{n} constructor' }), '連線失敗：{n} constructor');
  assert.equal(t('member.title', { id: 1 }), '成員 1 · Term {term}');
  assert.equal(t('member.name', {}), '成員 {id}');
});
