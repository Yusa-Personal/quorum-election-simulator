import { test } from 'node:test';
import assert from 'node:assert/strict';

// Imported straight from the TypeScript source through Node's type stripping, as
// web-hud.test.mjs does; ts-resolve.mjs must run before the dynamic imports.
import './ts-resolve.mjs';

const { protocolView } = await import('../web/src/protocols/index.ts');
const { raft } = await import('../web/src/protocols/raft.ts');
const { ClusterState } = await import('../web/src/sim/state.ts');
const { t, setLang } = await import('../web/src/i18n/index.ts');

// Every field is set, so a parameter taken from the wrong field shows.
const event = (type) => ({
  type, member: 1, peer: 4, message: 'heartbeat', granted: true, term: 7, role: 'Leader', leaderId: 2, votes: 3,
  failures: 6, halted: true, alive: true, contacted: 8, durationMs: 90, members: 5, paused: false, timeScale: 1, factor: 1, autoSlow: true,
});

// type: [params, tone, zh-Hant text, en text]
const LOGGED = {
  election_started: [{ member: 1, term: 7 }, 'info', '成員 1 發起選舉 · Term 7', 'Member 1 starts an election · Term 7'],
  vote_granted: [{ member: 1, peer: 4 }, 'vote', '成員 1 投給成員 4', 'Member 1 votes for member 4'],
  became_leader: [{ member: 1, votes: 3 }, 'good', '成員 1 以 3 票當選隊長', 'Member 1 becomes leader with 3 votes'],
  lost_quorum: [{ member: 1 }, 'bad', '成員 1 聯絡不到過半成員，退位', 'Member 1 cannot reach a majority and steps down'],
  halted: [{ member: 1 }, 'bad', '成員 1 選舉失敗太多次，停止運作', 'Member 1 failed too many elections and stopped'],
  stopped: [{ member: 1 }, 'bad', '成員 1 下線', 'Member 1 went down'],
  quorum_ended: [{}, 'bad', '所有成員都停了，稍後自動重新開局', 'All members have stopped; a new round starts shortly'],
};
const SILENT = ['quorum_started', 'status', 'message', 'election_timer', 'election_timer_stopped', 'became_follower', 'clock'];

function inLang(lang, f) {
  setLang(lang);
  try {
    return f();
  } finally {
    setLang('zh-Hant');
  }
}

/** A cluster of `n` members with the given fields changed per member id. */
function cluster(n, changes = {}) {
  const state = new ClusterState();
  state.apply({ ...event('quorum_started'), members: n }, 0);
  for (const [id, change] of Object.entries(changes)) Object.assign(state.members[id], change);
  return state;
}

test('protocolView finds Raft by id and falls back to it', () => {
  assert.equal(protocolView('raft'), raft);
  assert.equal(protocolView(), raft);
  assert.equal(protocolView('no-such-protocol'), raft);
});

test('Raft feed: the text, parameters and tone of each logged event', () => {
  for (const [type, [params, tone, zh, en]] of Object.entries(LOGGED)) {
    const line = raft.feed(event(type));
    assert.deepEqual(line.params, params, type);
    assert.equal(line.tone, tone, type);
    assert.equal(inLang('zh-Hant', () => t(line.key, line.params)), zh, type);
    assert.equal(inLang('en', () => t(line.key, line.params)), en, type);
  }
});

test('Raft feed: null for every other event type', () => {
  for (const type of SILENT) assert.equal(raft.feed(event(type)), null, type);
});

test('Raft offers a split vote exactly when two members can be paired', () => {
  const { offered, canRun } = raft.scenarios.splitVote;
  assert.equal(offered, true);
  const cases = [
    ['empty cluster', new ClusterState(), false],
    ['fresh cluster', cluster(3), true],
    ['one member', cluster(1), false],
    ['a leader and two followers', cluster(3, { 0: { role: 'Leader' } }), true],
    ['a leader and one follower', cluster(2, { 0: { role: 'Leader' } }), false],
    ['one of two is down', cluster(2, { 0: { alive: false } }), false],
    ['one of two has halted', cluster(2, { 0: { halted: true } }), false],
    ['no shared term', cluster(2, { 0: { term: 1 } }), false],
    ['one below the failure limit', cluster(2, { 0: { failures: 4 } }), true],
    ['one at the failure limit', cluster(2, { 0: { failures: 5 } }), false],
  ];
  for (const [name, state, want] of cases) assert.equal(canRun(state), want, name);
});

test('Raft stats: cells, values and marks', () => {
  const show = (state) =>
    raft.stats(state).map(({ id, labelKey, value, crown, pending, warn }) => [
      id, t(labelKey), typeof value === 'string' ? value : t(value.key, value.params),
      [crown && 'crown', pending && 'pending', warn && 'warn'].filter(Boolean).join(' '),
    ]);
  assert.deepEqual(show(cluster(5, { 2: { role: 'Leader', term: 3 } })), [
    ['term', '任期 Term', '3', ''],
    ['leader', '隊長 Leader', '成員 2', 'crown'],
    ['alive', '運作中', '5 / 5', ''],
    ['majority', '過半門檻', '3 票', ''],
  ]);
  const down = { alive: false };
  assert.deepEqual(inLang('en', () => show(cluster(3, { 0: down, 1: down }))), [
    ['term', 'Term', '0', ''],
    ['leader', 'Leader', 'Electing…', 'pending'],
    ['alive', 'Running', '1 / 3', 'warn'],
    ['majority', 'Majority', '2 votes', ''],
  ]);
  assert.equal(show(cluster(1, { 0: down }))[1][2], '—');
});
