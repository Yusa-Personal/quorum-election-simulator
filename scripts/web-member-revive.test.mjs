import { test } from 'node:test';
import assert from 'node:assert/strict';

// Imported straight from the TypeScript source through Node's type stripping, as
// web-hud.test.mjs does; ts-resolve.mjs must run before the dynamic imports.
import './ts-resolve.mjs';

const { protocolView } = await import('../web/src/protocols/index.ts');
const { raft, FRESH_REVIVE: RAFT_REVIVE } = await import('../web/src/protocols/raft.ts');
const { bully, FRESH_REVIVE: BULLY_REVIVE } = await import('../web/src/protocols/bully.ts');
const { ClusterState } = await import('../web/src/sim/state.ts');
const { t, setLang } = await import('../web/src/i18n/index.ts');

const neutral = protocolView('no-such-protocol');

// A SimEvent with every field at its zero value, as core.Event marshals it.
const ev = (type, fields = {}) => ({
  type, member: 0, peer: 0, granted: false, term: 0, leaderId: 0, votes: 0, failures: 0, halted: false, alive: false,
  contacted: 0, durationMs: 0, members: 0, paused: false, timeScale: 0, factor: 0, autoSlow: false, ...fields,
});

/** A cluster of `n` members of which the given ones have stopped. */
function cluster(n, ...stopped) {
  const state = new ClusterState();
  state.apply(ev('quorum_started', { members: n }), 0);
  for (const member of stopped) state.apply(ev('stopped', { member }), 0);
  return state;
}

/** A text as [zh-Hant, en]. */
function both(key, params) {
  try {
    return ['zh-Hant', 'en'].map((lang) => (setLang(lang), t(key, params)));
  } finally {
    setLang('zh-Hant');
  }
}

/** The ids of the members that the view lets a click bring back. */
const revivable = (view, state) => state.members.filter((m) => view.canRevive(state, m)).map((m) => m.id);

test('only Bully brings a stopped member back', () => {
  assert.deepEqual([RAFT_REVIVE, BULLY_REVIVE], [false, true]);
  const state = cluster(5, 1, 4);
  assert.deepEqual(revivable(bully, state), [1, 4]);
  for (const view of [raft, neutral]) assert.deepEqual(revivable(view, state), [], view.id);
});

test('Bully brings nobody back once no member is alive, and no live member', () => {
  assert.deepEqual(revivable(bully, cluster(3, 0, 1)), [0, 1]);
  assert.deepEqual(revivable(bully, cluster(3, 0, 1, 2)), []);
  assert.deepEqual(revivable(bully, cluster(3)), []);
});

test('the tip names the second click only where it brings a member back', () => {
  assert.deepEqual(both(bully.tipKey), [
    '點一下成員讓它下線，再點一下讓它回來 · 拖曳旋轉視角',
    'Click a member to take it down, again to bring it back · drag to rotate the view',
  ]);
  for (const view of [raft, neutral]) {
    assert.deepEqual(both(view.tipKey), ['點一下成員讓它下線 · 拖曳旋轉視角', 'Click a member to take it down · drag to rotate the view'], view.id);
  }
});

test('Bully writes a feed line for a revived member; the other views write none', () => {
  const line = bully.feed(ev('revived', { member: 4 }));
  assert.equal(line.tone, 'good');
  assert.deepEqual(both(line.key, line.params), ['成員 4 回來了', 'Member 4 is back']);
  for (const view of [raft, neutral]) assert.equal(view.feed(ev('revived', { member: 4 })), null, view.id);
});

test('a status with alive true after stopped makes the member live again', () => {
  const state = cluster(3);
  state.apply(ev('status', { member: 2, role: 'Leader', leaderId: 2, alive: true }), 0);
  state.apply(ev('stopped', { member: 2 }), 10);
  assert.deepEqual([state.members[2].alive, state.leader, state.aliveCount], [false, undefined, 2]);

  // The events of a revive, in the order in which core sends them.
  const before = state.members[2];
  assert.equal(state.apply(ev('revived', { member: 2 }), 20), false);
  state.apply(ev('status', { member: 2, role: 'Follower', leaderId: -1, alive: true }), 20);
  state.apply(ev('election_timer', { member: 2, durationMs: 1500 }), 20);
  assert.equal(state.members[2], before);
  assert.deepEqual(state.members[2], {
    id: 2, role: 'Follower', term: 0, leaderId: -1, failures: 0, alive: true, halted: false, timerStart: 20, timerDurationMs: 1500,
  });
  assert.equal(state.aliveCount, 3);
});
