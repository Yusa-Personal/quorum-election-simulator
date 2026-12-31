import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

// Runs the hook exactly as .claude/settings.json configures it, shell guard included.
const projectDir = fileURLToPath(new URL('..', import.meta.url));
const settings = JSON.parse(readFileSync(new URL('../.claude/settings.json', import.meta.url), 'utf8'));
const [entry] = settings.hooks.PreToolUse;
const command = entry.hooks[0].command;

function hook(call, gateValue) {
  const env = { ...process.env, CLAUDE_PROJECT_DIR: projectDir };
  delete env.AGENT_GATE_HOOK;
  if (gateValue !== undefined) env.AGENT_GATE_HOOK = gateValue;
  const r = spawnSync('sh', ['-c', command], { input: JSON.stringify(call), env, encoding: 'utf8' });
  return { code: r.status, stderr: r.stderr };
}
const bash = (cmd) => ({ tool_name: 'Bash', tool_input: { command: cmd } });
const merge = { tool_name: 'mcp__github__merge_pull_request', tool_input: { owner: 'o', repo: 'r', pullNumber: 1 } };
const refused = (call) => {
  const r = hook(call, '1');
  assert.equal(r.code, 2, JSON.stringify(call));
  assert.match(r.stderr, /^.+\n$/);
};
const allowed = (call) => assert.equal(hook(call, '1').code, 0, JSON.stringify(call));
const unset = (call) => {
  assert.equal(hook(call, undefined).code, 0, JSON.stringify(call));
  assert.equal(hook(call, '').code, 0, JSON.stringify(call));
};

test('settings match Bash and every merge_pull_request tool and block on failure', () => {
  const matcher = new RegExp(`^(?:${entry.matcher})$`);
  for (const name of ['Bash', 'mcp__github__merge_pull_request', 'mcp__other__merge_pull_request']) assert.ok(matcher.test(name), name);
  assert.equal(entry.hooks[0].onFailure, 'block');
});

test('merge tool: refused, other tools allowed, nothing refused when unset', () => {
  refused(merge);
  refused({ ...merge, tool_name: 'mcp__other__merge_pull_request' });
  allowed({ tool_name: 'mcp__github__get_pull_request', tool_input: {} });
  allowed({ tool_name: 'Read', tool_input: { file_path: '/x' } });
  unset(merge);
});

test('REST merge path: refused, other API paths allowed, nothing refused when unset', () => {
  refused(bash('gh api -X PUT repos/o/r/pulls/12/merge'));
  refused(bash('gh api --method PUT "repos/o/r/pulls/$N/merge" --input body.json'));
  allowed(bash('gh api repos/o/r/pulls/12'));
  allowed(bash('gh api repos/o/r/pulls/12/files'));
  allowed(bash('node /tmp/kit/src/cli.js merge --repo o/r --pr 12 --repo-dir .'));
  allowed(bash('node /tmp/kit/src/cli.js tend --repo o/r --repo-dir .'));
  allowed(bash('node /tmp/kit/src/cli.js pick --repo o/r --repo-dir .'));
  unset(bash('gh api -X PUT repos/o/r/pulls/12/merge'));
});

test('git push: forcing, --mirror, --all, or a main or preview/main destination refused', () => {
  for (const cmd of [
    'git push -f origin claude/item-a',
    'git push --force origin claude/item-a',
    'git push --force-with-lease origin claude/item-a',
    'git push --force-with-lease=claude/item-a:abc origin claude/item-a',
    'git push -uf origin claude/item-a',
    'git push origin +claude/item-a',
    'git push origin +HEAD:claude/item-a',
    'git push origin main',
    'git push origin refs/heads/main',
    'git push origin HEAD:main',
    'git push origin claude/item-a:main',
    'git push origin HEAD:refs/heads/main',
    'git push origin :main',
    "git push origin 'HEAD:main'",
    'git -C /repo push origin main',
    'git fetch origin && git push origin main',
    'git push origin preview/main',
    'git push origin HEAD:preview/main',
    'git push origin HEAD:refs/heads/preview/main',
    'git push --mirror origin',
    'git push --all origin',
  ]) refused(bash(cmd));
});

test('git push: an item branch and the commands the procedure uses allowed', () => {
  for (const cmd of [
    'git push origin claude/item-a',
    'git push -u origin claude/item-a',
    'git push origin HEAD:claude/item-a',
    'git push origin claude/item-main',
    'git push origin claude/item-main-menu',
    'git push origin HEAD:refs/heads/claude/item-main',
    'git commit -m "push to main"',
    'git checkout main',
    'git merge origin/main',
    'git merge origin/preview/main',
    'git checkout preview/main',
    'git log --oneline main',
    'git push -u origin claude/item-main-menu',
    'cd x && git push origin claude/item-a',
    'gh api -X POST repos/o/r/pulls -f title="fix: x" -f head=claude/item-a -f base=main',
    'gh api -X POST repos/o/r/pulls -f title="fix: x" -f head=claude/item-a -f base=preview/main',
    'gh api -X PATCH repos/o/r/pulls/12 -f title="[NEEDS-DECISION] feat(ui): add a counter"',
    'gh api -X POST repos/o/r/issues/12/comments -f body=review',
    'node /tmp/kit/src/cli.js tend --repo o/r --repo-dir /repo',
    'node /tmp/kit/src/cli.js merge --repo o/r --repo-dir /repo --pr 12',
    'node /tmp/kit/src/cli.js pick --repo o/r --repo-dir /repo',
  ]) allowed(bash(cmd));
});

test('git push: nothing refused when unset', () => {
  unset(bash('git push --force origin main'));
  unset(bash('git push origin HEAD:main'));
});
