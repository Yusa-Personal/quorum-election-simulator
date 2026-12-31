import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, test } from 'node:test';
import { fetchCommit, readBlob } from './git-fetch.mjs';

// The git helpers of the rule tests, on a throwaway repository and a shallow
// clone of it, as in a pull request job.
const dir = mkdtempSync(join(tmpdir(), 'rules-git-'));
after(() => rmSync(dir, { recursive: true, force: true }));
const git = (cwd, ...args) => execFileSync('git', args, { cwd, encoding: 'utf8' }).trim();
const origin = join(dir, 'origin');
const clone = join(dir, 'clone');
git(dir, 'init', '--quiet', origin);
const commit = (message) => {
  git(origin, '-c', 'user.name=t', '-c', 'user.email=t@t', 'commit', '--quiet', '--allow-empty', '-m', message);
  return git(origin, 'rev-parse', 'HEAD');
};
commit('first');
git(dir, 'clone', '--quiet', '--depth=1', `file://${origin}`, clone);
git(origin, 'config', 'uploadpack.allowAnySHA1InWant', 'true');

test('fetchCommit waits for another fetch that holds the shallow lock', async () => {
  const sha = commit('second');
  const lock = join(clone, '.git', 'shallow.lock');
  writeFileSync(lock, '');
  // Another test file's fetch, which lets go of the lock after a second.
  const other = spawn('sh', ['-c', `sleep 1; rm -f '${lock}'`], { stdio: 'ignore' });
  fetchCommit(sha, clone);
  await new Promise((done) => other.on('exit', done));
  assert.equal(git(clone, 'cat-file', '-t', sha), 'commit');
});

test('readBlob reads a screenshot larger than 1 MiB', () => {
  writeFileSync(join(origin, 'big.png'), Buffer.alloc(3 * 1024 * 1024, 7));
  git(origin, 'add', 'big.png');
  const sha = commit('big');
  assert.equal(readBlob(sha, 'big.png', origin).length, 3 * 1024 * 1024);
});
