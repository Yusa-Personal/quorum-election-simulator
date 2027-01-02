import { test } from 'node:test';
import assert from 'node:assert/strict';

// Imported straight from the TypeScript source through Node's type stripping, as
// web-hud.test.mjs does; ts-resolve.mjs must run before the dynamic imports.
import './ts-resolve.mjs';

const { protocolView } = await import('../web/src/protocols/index.ts');
const { raft, REVIVE_MODE: RAFT_REVIVE } = await import('../web/src/protocols/raft.ts');
const { bully, REVIVE_MODE: BULLY_REVIVE } = await import('../web/src/protocols/bully.ts');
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

test('Raft and Bully bring a stopped member back, the neutral view does not', () => {
  assert.deepEqual([RAFT_REVIVE, BULLY_REVIVE], ['persisted', 'fresh']);
  const state = cluster(5, 1, 4);
  for (const view of [raft, bully]) assert.deepEqual(revivable(view, state), [1, 4], view.id);
  assert.deepEqual(revivable(neutral, state), []);
});

test('Raft and Bully bring nobody back once no member is alive, and no live member', () => {
  for (const view of [raft, bully]) {
    assert.deepEqual(revivable(view, cluster(3, 0, 1)), [0, 1], view.id);
    assert.deepEqual(revivable(view, cluster(3, 0, 1, 2)), [], view.id);
    assert.deepEqual(revivable(view, cluster(3)), [], view.id);
  }
});

test('the tip names the second click only where it brings a member back', () => {
  for (const view of [raft, bully]) {
    assert.deepEqual(both(view.tipKey), [
      '點一下成員讓它下線，再點一下讓它回來 · 拖曳旋轉視角',
      'Click a member to take it down, again to bring it back · drag to rotate the view',
    ], view.id);
  }
  assert.deepEqual(both(neutral.tipKey), ['點一下成員讓它下線 · 拖曳旋轉視角', 'Click a member to take it down · drag to rotate the view']);
});

test('Raft and Bully each write their own feed line for a revived member; the neutral view writes none', () => {
  const line = bully.feed(ev('revived', { member: 4 }));
  assert.equal(line.tone, 'good');
  assert.deepEqual(both(line.key, line.params), ['成員 4 回來了', 'Member 4 is back']);
  const raftLine = raft.feed(ev('revived', { member: 4 }));
  assert.equal(raftLine.tone, 'good');
  assert.deepEqual(both(raftLine.key, raftLine.params), ['成員 4 從持久化狀態恢復', 'Member 4 recovered from persisted state']);
  assert.equal(neutral.feed(ev('revived', { member: 4 })), null);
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
