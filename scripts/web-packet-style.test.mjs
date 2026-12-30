import { test } from 'node:test';
import assert from 'node:assert/strict';

// Imported straight from the TypeScript source through Node's type stripping, as
// web-protocols.test.mjs does. packet-style.ts is a pure module with no imports.
import './ts-resolve.mjs';
import { PACKET_STYLES, packetStyle } from '../web/src/scene/packet-style.ts';

const { raft } = await import('../web/src/protocols/raft.ts');
const { MESSAGE_KINDS, bully } = await import('../web/src/protocols/bully.ts');

// kind: [style when not granted, style when granted]
const STYLES = {
  request_vote: ['letter', 'letter'],
  vote_reply: ['pebble', 'heart'],
  heartbeat: ['dot', 'dot'],
  heartbeat_reply: ['small-dot', 'small-dot'],
};
// The last two are names every plain object has.
const UNKNOWN = ['no-such-id', '', 'toString', 'constructor'];

test('Raft maps each message kind to its packet style, and only a vote reply depends on granted', () => {
  for (const [kind, [no, yes]] of Object.entries(STYLES)) {
    assert.equal(raft.packetStyle(kind, false), no, kind);
    assert.equal(raft.packetStyle(kind, true), yes, `${kind}, granted`);
  }
});

test('Raft maps each role to its pose and label key', () => {
  assert.deepEqual(raft.pose('Follower'), { pose: 'follower', labelKey: 'raft.role.follower' });
  assert.deepEqual(raft.pose('Candidate'), { pose: 'candidate', labelKey: 'raft.role.candidate' });
  assert.deepEqual(raft.pose('Leader'), { pose: 'leader', labelKey: 'raft.role.leader' });
});

test('an unknown message kind gets the neutral style', () => {
  for (const kind of UNKNOWN) {
    for (const granted of [false, true]) assert.equal(raft.packetStyle(kind, granted), 'neutral', kind);
  }
});

test('the scene knows every style Raft uses, and draws an unknown style id as neutral', () => {
  for (const id of [...Object.values(STYLES).flat(), 'neutral']) assert.equal(packetStyle(id), id);
  for (const id of UNKNOWN) assert.equal(packetStyle(id), 'neutral', id);
  assert.ok(PACKET_STYLES.includes('neutral'));
});

test('Bully maps its four kinds to four distinct styles that the scene knows', () => {
  const styles = { election: 'letter', answer: 'heart', coordinator: 'crown', heartbeat: 'dot' };
  assert.deepEqual(Object.keys(styles), MESSAGE_KINDS);
  assert.equal(new Set(Object.values(styles)).size, 4);
  for (const granted of [false, true]) {
    for (const [kind, style] of Object.entries(styles)) {
      assert.equal(bully.packetStyle(kind, granted), style, kind);
      assert.equal(packetStyle(style), style, kind);
    }
    for (const kind of [...UNKNOWN, 'request_vote']) assert.equal(bully.packetStyle(kind, granted), 'neutral', kind);
  }
});
