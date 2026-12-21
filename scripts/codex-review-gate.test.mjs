import { test } from 'node:test';
import assert from 'node:assert/strict';
import { evaluate, run } from './codex-review-gate.mjs';
const sha = 'a'.repeat(40);
const user = { id: 199175422, login: 'chatgpt-codex-connector[bot]' };
const summary = (overrides = {}) => ({ user, body: '<!-- codex-pull-request-review-summary -->\n<!-- codex-review-state:v1 ' + JSON.stringify({code_review: {commit_sha: sha, status: 'completed', has_any_findings: false, has_unresolved_findings: false, ...overrides}}) + ' -->' });
const finding = (body, overrides = {}) => ({ user, body, original_commit_id: sha, ...overrides });
const check = (comments = [summary()], findings = []) => evaluate({ sha, comments, findings }).state;

test('a completed review of the current SHA passes', () => assert.equal(check(), 'success'));
test('no review, in-progress review and old SHA stay pending', () => {
  assert.equal(check([]), 'pending');
  for (const status of ['queued', 'pending', 'running']) assert.equal(check([summary({status})]), 'pending');
  assert.equal(check([summary({commit_sha: 'b'.repeat(40)})]), 'pending');
});
test('failed and unsupported current review states require inspection', () => {
  for (const status of ['failed', 'unknown', undefined]) assert.equal(check([summary({status})]), 'error');
  assert.equal(check([summary({status: 'failed', commit_sha: 'b'.repeat(40)})]), 'pending');
});
test('a copied marker by another user is not trusted', () => {
  assert.equal(check([{...summary(), user: {id: 123, login: user.login}}]), 'pending');
});
test('duplicate or malformed summaries fail closed', () => {
  assert.equal(check([summary(), summary()]), 'error');
  assert.equal(check([{user, body: '<!-- codex-pull-request-review-summary --> broken'}]), 'error');
  assert.equal(check([{user, body: '<!-- codex-pull-request-review-summary --><!-- codex-review-state:v1 { -->'}]), 'error');
});
test('unknown or contradictory boolean values fail closed', () => {
  assert.equal(check([summary({has_any_findings: 'false'})]), 'error');
  assert.equal(check([summary({has_unresolved_findings: true})]), 'error');
});
for (const p of [0, 1]) test(`P${p} blocks, even if a thread was manually resolved`, () => {
  assert.equal(check([summary({has_any_findings: true})], [finding(`**[P${p}] Fix this**`)]), 'failure');
});
test('P2/P3 remain advisory even when unresolved', () => {
  assert.equal(check([summary({has_any_findings: true, has_unresolved_findings: true})], [finding('![P2 Badge](url) Optional'), finding('[P3] Nit')]), 'success');
});
test('unclassified or unavailable findings do not pass', () => {
  assert.equal(check([summary({has_any_findings: true})], []), 'error');
  assert.equal(check([summary({has_any_findings: true})], [finding('Unknown priority')]), 'error');
});
test('a current inline finding without its original commit invalidates even a clean or advisory result', () => {
  const unplaced = finding('[P1] Fix', {commit_id: sha, original_commit_id: undefined});
  assert.equal(check([summary()], [unplaced]), 'error');
  assert.equal(check([summary({has_any_findings: true})], [unplaced, finding('[P2] Optional')]), 'error');
});
test('old findings remapped to the new commit do not override a fresh clean review', () => {
  assert.equal(check([summary()], [finding('[P1] Old issue', {original_commit_id: 'b'.repeat(40), commit_id: sha})]), 'success');
});
test('human findings and bot replies are not new Codex findings', () => {
  for (const original_commit_id of [sha, undefined]) {
    const inline = finding('[P1]', {commit_id: sha, original_commit_id});
    assert.equal(check([summary()], [{...inline, user: {id: 1}}, {...inline, in_reply_to_id: 1}]), 'success');
  }
});

function harness({comments = [summary()], findings = [], reviews = [], changedHead = false, apiError = false} = {}) {
  const published = [];
  const methods = {comments: () => {}, findings: () => {}, reviews: () => {}};
  let reads = 0;
  const github = {
    rest: {
      pulls: {get: async () => ({data: {state: 'open', base: {ref: 'main'}, head: {sha: (++reads > 1 && changedHead) ? 'b'.repeat(40) : sha}}}), listReviewComments: methods.findings, listReviews: methods.reviews},
      issues: {listComments: methods.comments},
      repos: {createCommitStatus: async status => published.push(status)},
    },
    paginate: async method => {
      if (apiError) throw new Error('API unavailable');
      return method === methods.comments ? comments : method === methods.findings ? findings : reviews;
    },
  };
  const core = { info: () => {}, summary: {addHeading() {return this;}, addRaw() {return this;}, async write() {}} };
  return {published, args: {github, core, context: {repo: {owner: 'owner', repo: 'repo'}, payload: {issue: {number: 30}}, serverUrl: 'https://github.com', runId: 1}}};
}
test('writes status to PR head, first pending then success', async () => {
  const h = harness(); await run(h.args);
  assert.deepEqual(h.published.map(s => s.state), ['pending', 'success']);
  assert.ok(h.published.every(s => s.sha === sha && s.context === 'Codex Review Gate'));
});
test('API failure revokes old success and writes error', async () => {
  const h = harness({apiError: true}); await assert.rejects(run(h.args), /API unavailable/);
  assert.deepEqual(h.published.map(s => s.state), ['pending', 'error']);
});
test('head change during evaluation never receives a stale success', async () => {
  const h = harness({changedHead: true}); await run(h.args);
  assert.deepEqual(h.published.map(s => s.state), ['pending']);
});
test('review-body P1 and changes-requested also block', async () => {
  for (const review of [{body: '[P1] Fix', state: 'COMMENTED'}, {body: '', state: 'CHANGES_REQUESTED'}]) {
    const h = harness({reviews: [{user, commit_id: sha, ...review}]}); await run(h.args);
    assert.equal(h.published.at(-1).state, 'failure');
  }
});

test('priority comes from the title, not explanatory prose', () => {
  const comments = [summary({has_any_findings: true, has_unresolved_findings: true})];
  assert.equal(check(comments, [finding('**<sub><sub>![P2 Badge](https://example.test/P2)</sub></sub> Advisory**\n\nThis explains the P1 policy.')]), 'success');
  assert.equal(check(comments, [finding('[P3] Advisory\nP0 is discussed here.')]), 'success');
  assert.equal(check(comments, [finding('[P4] Unknown\nThis mentions P2.')]), 'error');
  assert.equal(check(comments, [finding('Unclassified\n[P2] Quoted explanation')]), 'error');
});
test('review-body prose does not override a P2 title', async () => {
  const h = harness({comments: [summary({has_any_findings: true, has_unresolved_findings: true})], reviews: [{user, commit_id: sha, state: 'COMMENTED', body: '[P2] Advisory\nThis discusses P1 blocking.'}]});
  await run(h.args);
  assert.equal(h.published.at(-1).state, 'success');
});

test('advisory inline feedback cannot hide an unknown review-body finding', async () => {
  for (const body of ['[P4] Unknown priority', 'Unclassified finding', '[P2] Advisory\n[P4] Unknown priority']) {
    const h = harness({comments: [summary({has_any_findings: true})], findings: [finding('[P2] Advisory')], reviews: [{user, commit_id: sha, state: 'COMMENTED', body}]});
    await run(h.args);
    assert.equal(h.published.at(-1).state, 'error');
  }
});
test('bulleted review-body P1 blocks even alongside an advisory inline finding', async () => {
  const h = harness({comments: [summary({has_any_findings: true})], findings: [finding('[P2] Advisory')], reviews: [{user, commit_id: sha, state: 'COMMENTED', body: '- [P1] Blocking finding'}]});
  await run(h.args);
  assert.equal(h.published.at(-1).state, 'failure');
});
test('known receipt boilerplate is not treated as an unclassified finding', async () => {
  const h = harness({reviews: [{user, commit_id: sha, state: 'COMMENTED', body: '<!-- codex-review-receipt:v1 -->\n### Codex Review\nReviewed commit: abc'}]});
  await run(h.args);
  assert.equal(h.published.at(-1).state, 'success');
});

// Merge groups: one verdict on the group commit, from fresh reads of every PR in the group.
const groupSha = 'c'.repeat(40);
const headOf = n => String(n % 10).repeat(40);
const reviewed = n => ({...summary(), body: summary().body.replace(sha, headOf(n))});
const entry = (position, number, oid = groupSha) => ({position, headCommit: {oid}, pullRequest: {number, headRefOid: headOf(number)}});
const squash = n => ({commit: {message: `feat: change ${n} (#${n})\n\nbody`}});
function groupHarness({prs = {31: {}, 32: {}}, entries, compare, apiError = false} = {}) {
  const numbers = Object.keys(prs).map(Number);
  entries ??= numbers.map((n, i) => entry(i + 1, n, i === numbers.length - 1 ? groupSha : 'd'.repeat(40)));
  const published = [];
  const reads = {};
  const methods = {comments: () => {}, findings: () => {}, reviews: () => {}};
  const data = n => ({comments: [reviewed(n)], findings: [], reviews: [], head: headOf(n), state: 'open', ...prs[n]});
  const github = {
    graphql: async () => { if (apiError) throw new Error('API unavailable'); return {repository: {mergeQueue: {entries: {nodes: entries}}}}; },
    rest: {
      pulls: {get: async ({pull_number: n}) => {
        const pr = data(n); reads[n] = (reads[n] ?? 0) + 1;
        return {data: {state: pr.state, base: {ref: 'main'}, head: {sha: reads[n] > 1 && pr.changedHead ? 'e'.repeat(40) : pr.head}}};
      }, listReviewComments: methods.findings, listReviews: methods.reviews},
      issues: {listComments: methods.comments},
      repos: {createCommitStatus: async status => published.push(status), compareCommits: async () => ({data: compare})},
    },
    paginate: async (method, {issue_number, pull_number}) => {
      const pr = data(issue_number ?? pull_number);
      return method === methods.comments ? pr.comments : method === methods.findings ? pr.findings : pr.reviews;
    },
  };
  const core = { info: () => {}, summary: {addHeading() {return this;}, addRaw() {return this;}, async write() {}} };
  const payload = {merge_group: {head_sha: groupSha, base_sha: 'd'.repeat(40), head_ref: 'refs/heads/gh-readonly-queue/main/pr-32-x', base_ref: 'refs/heads/main'}};
  return {published, args: {github, core, context: {eventName: 'merge_group', repo: {owner: 'owner', repo: 'repo'}, payload, serverUrl: 'https://github.com', runId: 1}}};
}
const groupRun = async options => { const h = groupHarness(options); await run(h.args); return h.published; };

test('a merge group passes only when every pull request in it passes', async () => {
  const published = await groupRun();
  assert.deepEqual(published.map(s => s.state), ['pending', 'success']);
  assert.ok(published.every(s => s.sha === groupSha && s.context === 'Codex Review Gate'));
  assert.match(published.at(-1).description, /#31 #32/);
});
test('one blocked or pending pull request fails the group and is named', async () => {
  const blocked = {comments: [reviewed(32)], findings: [finding('[P1] Fix', {original_commit_id: headOf(32)})]};
  for (const [pr, pattern] of [[blocked, /^#32 failure/], [{comments: [summary()]}, /^#32 pending/], [{comments: []}, /^#32 pending/]]) {
    const published = await groupRun({prs: {31: {}, 32: pr}});
    assert.equal(published.at(-1).state, 'failure');
    assert.match(published.at(-1).description, pattern);
  }
});
test('entries after the group commit are not part of the group', async () => {
  const entries = [entry(1, 31, 'd'.repeat(40)), entry(2, 32), entry(3, 33, 'f'.repeat(40))];
  const published = await groupRun({prs: {31: {}, 32: {}, 33: {comments: []}}, entries});
  assert.equal(published.at(-1).state, 'success');
  assert.doesNotMatch(published.at(-1).description, /#33/);
});
test('a group whose pull requests cannot be determined never passes', async () => {
  const unmapped = {status: 'ahead', total_commits: 2, commits: [squash(31), {commit: {message: 'direct commit'}}]};
  const truncated = {status: 'ahead', total_commits: 3, commits: [squash(31), squash(32)]};
  for (const compare of [unmapped, truncated, {status: 'diverged', total_commits: 1, commits: [squash(31)]}, {status: 'ahead', total_commits: 0, commits: []}]) {
    const published = await groupRun({entries: [], compare});
    assert.deepEqual(published.map(s => s.state), ['pending', 'failure']);
    assert.match(published.at(-1).description, /Could not determine/);
  }
  const malformed = [{...entry(1, 31), pullRequest: null}];
  assert.equal((await groupRun({entries: malformed, compare: {status: 'ahead', total_commits: 1, commits: [squash(31)]}})).at(-1).state, 'failure');
});
test('without a queue entry, commit titles may identify the group only when every commit maps', async () => {
  const compare = {status: 'ahead', total_commits: 2, commits: [squash(31), squash(32)]};
  assert.equal((await groupRun({entries: [], compare})).at(-1).state, 'success');
  assert.equal((await groupRun({entries: [], compare: {...compare, commits: [squash(31), squash(31)]}})).at(-1).state, 'failure');
});
test('a pull request head that changed after queueing or during evaluation fails the group', async () => {
  let published = await groupRun({prs: {31: {}, 32: {head: 'e'.repeat(40)}}});
  assert.match(published.at(-1).description, /^#32 head changed/);
  published = await groupRun({prs: {31: {changedHead: true}, 32: {}}});
  assert.equal(published.at(-1).state, 'failure');
  assert.match(published.at(-1).description, /^#31 changed during evaluation/);
  published = await groupRun({prs: {31: {}, 32: {state: 'closed'}}});
  assert.match(published.at(-1).description, /^#32 is not an open/);
});
test('an API failure in a merge group writes error, never success', async () => {
  const h = groupHarness({apiError: true});
  await assert.rejects(run(h.args), /API unavailable/);
  assert.deepEqual(h.published.map(s => s.state), ['pending', 'error']);
});
