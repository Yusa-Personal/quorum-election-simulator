import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';

// docs/night-runner.md section 4.2: on a night run's branch, an existing test
// file that the queue item does not name stays unchanged, so a run cannot pass
// the full check by editing a test nobody expected to change. What a run does
// to a test the item names is for the critic, the native review and the
// owner. Other branches are not checked: their pull requests are not merged
// unattended. A detached HEAD outside a pull request job has no branch name
// and is not checked either; the pull request job then is.
const RULE = 'docs/night-runner.md section 4.2';
const ITEM_BRANCH = /^claude\/item-([a-z0-9-]+)$/;
const LANE_BASE = 'origin/preview/main';

// Go tests, the scripts' tests and Go test data.
export const guarded = (file) =>
  file.endsWith('_test.go') || /\.test\.(mjs|js|ts)$/.test(file) || /(^|\/)testdata\//.test(file);

// `changes` is the output of `git diff --name-status --no-renames`, in which a
// moved file is a deleted one and an added one. A path under "Out of scope" is
// one the item leaves alone, so only the text before that heading names files.
export function unnamed(changes, item) {
  const inScope = item.split('\n## Out of scope')[0];
  return changes
    .split('\n')
    .map((line) => line.split('\t'))
    .filter(([status, file]) => status !== 'A' && file !== undefined && guarded(file) && !inScope.includes(file))
    .map(([, file]) => `${file}: the queue item does not name this existing test file; restore it, or report the item as blocked (${RULE})`);
}

const git = (...args) => execFileSync('git', args, { encoding: 'utf8' }).trim();

// In a pull request job HEAD is GitHub's merge commit, whose first parent is
// the base, and the checkout holds that one commit only.
function baseOf(pullRequestJob) {
  if (!pullRequestJob) return git('merge-base', LANE_BASE, 'HEAD');
  const parent = /^parent (\w+)$/m.exec(git('cat-file', '-p', 'HEAD'))?.[1];
  if (parent === undefined) throw new Error('HEAD has no parent, so the base of this pull request is unknown');
  git('fetch', '--quiet', '--no-tags', '--depth=1', 'origin', parent);
  return parent;
}

test('unnamed reports changed or deleted existing tests that the item does not name', () => {
  const changes = [
    'M\tinternal/core/changed_test.go',
    'D\tscripts/deleted.test.mjs',
    'M\tinternal/engine/testdata/seed.json',
    'M\tinternal/core/out_test.go',
    'A\tinternal/core/added_test.go',
    'M\tinternal/core/named_test.go',
    'M\tinternal/core/code.go',
  ].join('\n');
  const item = '## Goal\n\nProof: `internal/core/named_test.go`.\n\n## Out of scope\n\n- `internal/core/out_test.go`\n';
  assert.deepEqual(
    unnamed(changes, item).map((message) => message.replace(/:.*/, '')),
    ['internal/core/changed_test.go', 'scripts/deleted.test.mjs', 'internal/engine/testdata/seed.json', 'internal/core/out_test.go'],
  );
  assert.ok(unnamed(changes, item)[0].endsWith(`(${RULE})`));
  assert.deepEqual(unnamed('', item), []);
});

test('this branch leaves every existing test file its queue item does not name unchanged', { timeout: 60_000 }, () => {
  const pullRequestBranch = process.env.GITHUB_HEAD_REF ?? '';
  const id = ITEM_BRANCH.exec(pullRequestBranch || git('branch', '--show-current'))?.[1];
  if (id === undefined) return;
  const base = baseOf(pullRequestBranch !== '');
  const changes = git('diff', '--name-status', '--no-renames', base);
  const item = git('show', `${base}:.agent-line/queue/${id}.md`);
  assert.deepEqual(unnamed(changes, item), []);
});
