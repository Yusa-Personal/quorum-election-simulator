import { test } from 'node:test';
import assert from 'node:assert/strict';

// Imported straight from the TypeScript source through Node's type stripping, as
// web-hud.test.mjs does; ts-resolve.mjs must run before the dynamic imports.
import './ts-resolve.mjs';

const { ownView, protocolView } = await import('../web/src/protocols/index.ts');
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

/** The cells of a view as [id, label, value, marks], in the current language. */
const cells = (view, state) =>
  view.stats(state).map(({ id, labelKey, value, crown, pending, warn }) => [
    id, t(labelKey), typeof value === 'string' ? value : t(value.key, value.params),
    [crown && 'crown', pending && 'pending', warn && 'warn'].filter(Boolean).join(' '),
  ]);

test('protocolView finds Raft by id, and gives Raft without an id', () => {
  assert.equal(protocolView('raft'), raft);
  assert.equal(protocolView(), raft);
});

test('protocolView gives an unknown id the neutral view, named by the id', () => {
  // The last one is a name every plain object has.
  for (const id of ['no-such-protocol', 'Raft', 'constructor']) {
    const view = protocolView(id);
    assert.notEqual(view, raft, id);
    assert.deepEqual([view.id, view.name], [id, id]);
  }
});

test('ownView finds only a view made for the protocol', () => {
  assert.equal(ownView('raft'), raft);
  for (const id of ['no-such-protocol', '', null, undefined]) assert.equal(ownView(id), undefined, String(id));
});

const neutral = protocolView('no-such-protocol');

test('neutral stats: the leader and the running count, which is never marked', () => {
  const down = { alive: false };
  assert.deepEqual(cells(neutral, cluster(5, { 2: { role: 'Leader', term: 3 } })), [
    ['leader', '隊長 Leader', '成員 2', 'crown'],
    ['alive', '運作中', '5 / 5', ''],
  ]);
  assert.deepEqual(inLang('en', () => cells(neutral, cluster(3, { 0: down, 1: down }))), [
    ['leader', 'Leader', 'Electing…', 'pending'],
    ['alive', 'Running', '1 / 3', ''],
  ]);
  assert.deepEqual(cells(neutral, cluster(1, { 0: down })), [
    ['leader', '隊長 Leader', '—', 'pending'],
    ['alive', '運作中', '0 / 1', ''],
  ]);
});

test('neutral poses: any role but Leader and Candidate is a follower', () => {
  // role: [pose, zh-Hant label, en label]
  const poses = {
    Leader: ['leader', '隊長', 'Leader'],
    Candidate: ['candidate', '候選人', 'Candidate'],
    Follower: ['follower', '追隨者', 'Follower'],
    NoSuchRole: ['follower', '追隨者', 'Follower'],
    '': ['follower', '追隨者', 'Follower'],
  };
  for (const [role, [pose, zh, en]] of Object.entries(poses)) {
    const shown = neutral.pose(role);
    assert.equal(shown.pose, pose, role);
    assert.equal(t(shown.labelKey), zh, role);
    assert.equal(inLang('en', () => t(shown.labelKey)), en, role);
  }
});

test('neutral packets always have the neutral style', () => {
  for (const kind of ['request_vote', 'vote_reply', 'heartbeat', 'no-such-kind', '']) {
    for (const granted of [false, true]) assert.equal(neutral.packetStyle(kind, granted), 'neutral', kind);
  }
});

test('neutral feed: text without a term or votes, and null for every other event type', () => {
  const logged = {
    election_started: ['info', '成員 1 發起選舉', 'Member 1 starts an election'],
    became_leader: ['good', '成員 1 成為隊長', 'Member 1 becomes leader'],
    stopped: ['bad', '成員 1 下線', 'Member 1 went down'],
    quorum_ended: ['bad', '所有成員都停了，稍後自動重新開局', 'All members have stopped; a new round starts shortly'],
  };
  for (const type of [...Object.keys(LOGGED), ...SILENT]) {
    const line = neutral.feed(event(type));
    if (!(type in logged)) {
      assert.equal(line, null, type);
      continue;
    }
    const [tone, zh, en] = logged[type];
    assert.equal(line.tone, tone, type);
    assert.equal(t(line.key, line.params), zh, type);
    assert.equal(inLang('en', () => t(line.key, line.params)), en, type);
  }
});

test('neutral view: member states and one message in the legend, no split vote, titles without a term', () => {
  assert.deepEqual(neutral.legend.map(({ column, icon }) => [column, icon]), [
    ['members', 'leader'], ['members', 'candidate'], ['members', 'countdown'], ['members', 'down'], ['messages', 'no'],
  ]);
  assert.equal(neutral.scenarios.splitVote.offered, false);
  assert.equal(t(neutral.memberTitleKey, { id: 2, term: 3 }), '成員 2');
  assert.equal(t(raft.memberTitleKey, { id: 2, term: 3 }), '成員 2 · Term 3');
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
  const show = (state) => cells(raft, state);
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
