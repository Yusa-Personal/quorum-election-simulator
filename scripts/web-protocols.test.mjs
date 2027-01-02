import { test } from 'node:test';
import assert from 'node:assert/strict';

// Imported straight from the TypeScript source through Node's type stripping, as
// web-hud.test.mjs does; ts-resolve.mjs must run before the dynamic imports.
import './ts-resolve.mjs';

const { ownView, protocolView } = await import('../web/src/protocols/index.ts');
const { raft, REVIVE_MODE: RAFT_REVIVE_MODE } = await import('../web/src/protocols/raft.ts');
const { MESSAGE_KINDS, REVIVE_MODE: BULLY_REVIVE_MODE, bully } = await import('../web/src/protocols/bully.ts');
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
  revived: [{ member: 1 }, 'good', '成員 1 從持久化狀態恢復', 'Member 1 recovered from persisted state'],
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

/** A key's text as [zh-Hant, en]. */
const both = (key, params) => [t(key, params), inLang('en', () => t(key, params))];

test('protocolView and ownView find Bully by id', () => {
  assert.equal(protocolView('bully'), bully);
  assert.equal(ownView('bully'), bully);
});

test('Bully stats: the coordinator, the highest live ID and the running count, which is never marked', () => {
  const down = { alive: false };
  assert.deepEqual(cells(bully, cluster(5, { 4: { role: 'Leader' } })), [
    ['leader', '協調者', '成員 4', 'crown'],
    ['highest', '最高存活編號', '4', ''],
    ['alive', '運作中', '5 / 5', ''],
  ]);
  // The stopped coordinator keeps its role, and does not count.
  assert.deepEqual(inLang('en', () => cells(bully, cluster(5, { 0: down, 1: down, 3: down, 4: { ...down, role: 'Leader' } }))), [
    ['leader', 'Coordinator', 'Electing…', 'pending'],
    ['highest', 'Highest live ID', '2', ''],
    ['alive', 'Running', '1 / 5', ''],
  ]);
  // Member 0 is a live member like any other.
  assert.equal(cells(bully, cluster(2, { 1: down }))[1][2], '0');
  for (const state of [cluster(2, { 0: down, 1: down }), new ClusterState()]) {
    assert.deepEqual(cells(bully, state).slice(0, 2).map((c) => c[2]), ['—', '—']);
  }
});

test('Bully poses: the pose and the label of each role', () => {
  const poses = {
    Leader: ['leader', '協調者', 'Coordinator'],
    Candidate: ['candidate', '選舉中', 'Electing'],
    Follower: ['follower', '成員', 'Member'],
    NoSuchRole: ['follower', '成員', 'Member'],
  };
  for (const [role, [pose, ...texts]] of Object.entries(poses)) {
    const shown = bully.pose(role);
    assert.equal(shown.pose, pose, role);
    assert.deepEqual(both(shown.labelKey), texts, role);
  }
});

test('Bully feed: the text and tone of each logged event, and null for every other type', () => {
  const logged = {
    election_started: ['info', '成員 1 發起選舉', 'Member 1 starts an election'],
    became_leader: ['good', '成員 1 成為協調者', 'Member 1 becomes coordinator'],
    became_follower: ['info', '成員 1 接受協調者', 'Member 1 accepts the coordinator'],
    stopped: ['bad', '成員 1 下線', 'Member 1 went down'],
    revived: ['good', '成員 1 回來了', 'Member 1 is back'],
    quorum_ended: ['bad', '所有成員都停了，稍後自動重新開局', 'All members have stopped; a new round starts shortly'],
  };
  for (const type of [...Object.keys(LOGGED), ...SILENT]) {
    const line = bully.feed(event(type));
    if (!(type in logged)) {
      assert.equal(line, null, type);
      continue;
    }
    const [tone, ...texts] = logged[type];
    assert.equal(line.tone, tone, type);
    assert.deepEqual(both(line.key, line.params), texts, type);
  }
});

test('Bully legend: four member states, and one distinct icon per message kind', () => {
  const column = (name) => bully.legend.filter((e) => e.column === name).map((e) => [e.icon, ...both(e.key)]);
  assert.deepEqual(column('members'), [
    ['leader', '協調者', 'Coordinator'],
    ['candidate', '選舉中', 'Electing'],
    ['countdown', '選舉倒數（沒有協調者時）', 'Countdown (no coordinator)'],
    ['down', '停止', 'Down'],
  ]);
  const messages = column('messages');
  assert.deepEqual(messages, [
    ['ask', '選舉 Election', 'Election'],
    ['yes', '回應 Answer', 'Answer'],
    ['crown', '宣告 Coordinator', 'Coordinator'],
    ['beat', '心跳 Heartbeat', 'Heartbeat'],
  ]);
  assert.equal(new Set(messages.map(([icon]) => icon)).size, MESSAGE_KINDS.length);
});

test('Bully names no term and offers no split vote; each view labels its own stop button', () => {
  assert.deepEqual(both(bully.subtitleKey), ['Bully 選舉 · 每位成員就是一個節點', 'Bully election · each member is one node']);
  assert.deepEqual(both(bully.memberTitleKey, { id: 2, term: 3 }), ['成員 2', 'Member 2']);
  assert.equal(bully.scenarios.splitVote.offered, false);
  assert.deepEqual(both(bully.stopLeaderKey), ['讓協調者下線', 'Stop coordinator']);
  for (const view of [raft, neutral]) assert.deepEqual(both(view.stopLeaderKey), ['讓隊長下線', 'Stop leader']);
});

test('the revive mode of each view, and the title that names persisted recovery only for Raft', () => {
  assert.deepEqual([RAFT_REVIVE_MODE, BULLY_REVIVE_MODE], ['persisted', 'fresh']);
  assert.deepEqual([raft, bully, neutral].map((view) => view.reviveMode), ['persisted', 'fresh', 'none']);
  assert.deepEqual(both(raft.reviveTitleKey, { id: 2, term: 3 }), [
    '成員 2 · Term 3（點一下從持久化狀態恢復）',
    'Member 2 · Term 3 (click to recover from persisted state)',
  ]);
  for (const view of [bully, neutral]) assert.equal(view.reviveTitleKey, undefined, view.id);
});
