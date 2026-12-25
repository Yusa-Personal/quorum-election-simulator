import { test } from 'node:test';
import assert from 'node:assert/strict';

// Imported straight from the TypeScript source through Node's type stripping,
// as web-hud.test.mjs does. index.ts imports zh-Hant without an extension,
// which ts-resolve.mjs resolves, so it is imported dynamically after it.
import './ts-resolve.mjs';
import { zhHant } from '../web/src/i18n/zh-Hant.ts';
import { en } from '../web/src/i18n/en.ts';

const { t, getLang, setLang, onLangChange, detectLang, withLang } = await import('../web/src/i18n/index.ts');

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
  assert.equal(t('raft.log.becameLeader', { member: 2, votes: 3 }), '成員 2 以 3 票當選隊長');
  assert.equal(t('raft.votes', { n: 0 }), '0 票');
  assert.equal(t('log.connectFailed', { error: '{n} constructor' }), '連線失敗：{n} constructor');
  assert.equal(t('member.title', { id: 1 }), '成員 1 · Term {term}');
  assert.equal(t('member.name', {}), '成員 {id}');
});

const kind = (entry) => typeof entry;

test('en and zh-Hant have identical keys, the same kind per key, and no empty text', () => {
  assert.deepEqual(Object.keys(en).sort(), Object.keys(zhHant).sort());
  for (const key of Object.keys(zhHant)) assert.equal(kind(en[key]), kind(zhHant[key]), key);
  for (const [name, dict] of [['en', en], ['zh-Hant', zhHant]]) {
    for (const [key, entry] of Object.entries(dict)) {
      const text = typeof entry === 'function' ? entry(SAMPLE) : entry;
      assert.equal(typeof text, 'string', `${name} ${key}`);
      assert.notEqual(text.trim(), '', `${name} ${key}`);
    }
  }
});

test('en and zh-Hant use the same placeholders per key', () => {
  const names = (text) => [...text.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();
  for (const key of Object.keys(zhHant)) assert.deepEqual(names(en[key]), names(zhHant[key]), key);
});

test('t reads the current language; setLang tells listeners once per change', () => {
  assert.equal(getLang(), 'zh-Hant');
  const seen = [];
  onLangChange((lang) => seen.push(lang));
  try {
    setLang('en');
    assert.equal(getLang(), 'en');
    assert.equal(t('member.name', { id: 3 }), 'Member 3');
    assert.equal(t('raft.role.leader'), 'Leader');
    assert.equal(t('hud.lang'), '中');
    setLang('en');
    assert.deepEqual(seen, ['en']);
  } finally {
    setLang('zh-Hant');
  }
  assert.deepEqual(seen, ['en', 'zh-Hant']);
  assert.equal(t('member.name', { id: 3 }), '成員 3');
  assert.equal(t('hud.lang'), 'EN');
});

test('English role names and member names', () => {
  assert.deepEqual(
    ['raft.role.leader', 'raft.role.candidate', 'raft.role.follower', 'role.down'].map((k) => en[k]),
    ['Leader', 'Candidate', 'Follower', 'Down'],
  );
  assert.equal(en['member.name'], 'Member {id}');
});

test('detectLang: a valid lang query parameter comes first', () => {
  assert.equal(detectLang('?lang=en', 'zh-Hant', ['zh-TW']), 'en');
  assert.equal(detectLang('?lang=zh-Hant', 'en', ['en-US']), 'zh-Hant');
  assert.equal(detectLang('?fps&lang=en', null, ['zh-TW']), 'en');
});

test('detectLang: any other lang value is ignored', () => {
  for (const q of ['?lang=fr', '?lang=EN', '?lang=zh', '?lang=zh-TW', '?lang=', '?lang']) {
    assert.equal(detectLang(q, 'en', ['zh-TW']), 'en', q);
    assert.equal(detectLang(q, null, ['zh-TW']), 'zh-Hant', q);
  }
});

test('detectLang: the saved choice comes second', () => {
  assert.equal(detectLang('', 'en', ['zh-TW']), 'en');
  assert.equal(detectLang('', 'zh-Hant', ['en-US']), 'zh-Hant');
  assert.equal(detectLang('?members=5', 'en', ['zh-Hant-TW']), 'en');
});

test('detectLang: any other saved value is ignored', () => {
  for (const saved of ['fr', 'EN', 'zh', '', null, undefined]) {
    assert.equal(detectLang('', saved, ['en-US']), 'en', String(saved));
    assert.equal(detectLang('', saved, ['zh-TW']), 'zh-Hant', String(saved));
  }
});

test('detectLang: then the first preferred language, zh tags (Simplified included) give zh-Hant', () => {
  for (const tag of ['zh', 'zh-TW', 'zh-HK', 'zh-Hant', 'zh-CN', 'zh-SG', 'zh-Hans', 'ZH-tw']) {
    assert.equal(detectLang('', null, [tag, 'en']), 'zh-Hant', tag);
  }
  for (const tag of ['en', 'en-US', 'ja', 'fr-FR', 'yue']) {
    assert.equal(detectLang('', null, [tag, 'zh-TW']), 'en', tag);
  }
  assert.equal(detectLang('', null, []), 'en');
});

test('withLang rewrites only the lang parameter and keeps the others as written', () => {
  assert.equal(withLang('?lang=en', 'zh-Hant'), '?lang=zh-Hant');
  assert.equal(withLang('?fps&lang=zh-Hant&members=5', 'en'), '?fps&lang=en&members=5');
  assert.equal(withLang('?lang', 'en'), '?lang=en');
  assert.equal(withLang('?lang=fr&fps', 'en'), '?lang=en&fps');
  assert.equal(withLang('?fps', 'en'), '?fps');
  assert.equal(withLang('', 'en'), '');
});
