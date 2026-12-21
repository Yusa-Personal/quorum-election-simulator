const BOT_ID = 199175422;
const BOT_LOGIN = 'chatgpt-codex-connector[bot]';
const CONTEXT = 'Codex Review Gate';
const trusted = (item) => item.user?.id === BOT_ID && item.user?.login === BOT_LOGIN;
const result = (state, description) => ({ state, description });

function titleOf(body) {
  return (body || '').trim().split('\n')[0].replace(/<[^>]*>/g, '').replace(/^[\s#*_>-]+/, '').replace(/^\d+[.)]\s+/, '');
}

function priority(body) {
  // Only the finding title's explicit label is authoritative, never prose.
  const title = titleOf(body);
  const match = title.match(/^(?:\[P([0-3])\](?=\s|$)|!\[P([0-3]) Badge\]\([^)]*\))/);
  return match ? Number(match[1] ?? match[2]) : null;
}

export function evaluate({ sha, comments, findings }) {
  const summaries = comments.filter(c => trusted(c) && c.body?.includes('<!-- codex-pull-request-review-summary -->'));
  if (summaries.length === 0) return result('pending', 'Waiting for Codex review of the latest commit');
  if (summaries.length !== 1) return result('error', 'Ambiguous Codex summaries; inspect the review');
  const matches = [...summaries[0].body.matchAll(/<!-- codex-review-state:v1 ([\s\S]*?) -->/g)];
  if (matches.length !== 1) return result('error', 'Unsupported Codex summary format');
  let review;
  try { review = JSON.parse(matches[0][1]).code_review; } catch { /* Fail closed below. */ }
  if (!review || typeof review.commit_sha !== 'string') return result('error', 'Invalid Codex review state');
  if (review.commit_sha !== sha) return result('pending', 'Waiting for Codex review of the latest commit');
  if (['running', 'pending', 'queued'].includes(review.status)) return result('pending', 'Codex review is not complete');
  if (review.status !== 'completed') return result('error', 'Failed or unsupported Codex review state');
  if (typeof review.has_any_findings !== 'boolean' || typeof review.has_unresolved_findings !== 'boolean' ||
      (!review.has_any_findings && review.has_unresolved_findings)) {
    return result('error', 'Invalid Codex findings state');
  }
  // Use the original review commit, not commit_id (which GitHub can remap after a push).
  const inline = findings.filter(c => trusted(c) && !c.in_reply_to_id);
  if (inline.some(c => c.commit_id === sha && !c.original_commit_id)) {
    return result('error', 'Codex finding is missing its original commit');
  }
  const current = inline.filter(c => c.original_commit_id === sha);
  const priorities = current.map(c => priority(c.body));
  if (priorities.some(p => p !== null && p <= 1)) return result('failure', 'Codex found P0/P1; fix and push a new commit for review');
  if (priorities.some(p => p === null)) return result('error', 'Unclassified Codex finding; inspect the review');
  if (review.has_any_findings && current.length === 0) return result('error', 'Findings reported but severity could not be verified');
  return result('success', current.length ? 'Latest commit reviewed; P2/P3 findings are advisory' : 'Latest commit reviewed; no blocking findings');
}

// Reads a PR's comments and reviews fresh and evaluates them against `sha`.
async function assess({ github, repo, number, sha }) {
  const [comments, findings, reviews] = await Promise.all([
    github.paginate(github.rest.issues.listComments, { ...repo, issue_number: number, per_page: 100 }),
    github.paginate(github.rest.pulls.listReviewComments, { ...repo, pull_number: number, per_page: 100 }),
    github.paginate(github.rest.pulls.listReviews, { ...repo, pull_number: number, per_page: 100 }),
  ]);
  const bodies = reviews.filter(r => trusted(r) && r.commit_id === sha && r.state !== 'PENDING');
  const bodyFindings = bodies.flatMap(r => {
    const body = (r.body || '').trim();
    if (!body) return [];
    // Keep unknown labels too: dropping them would turn ambiguity into approval.
    const candidates = body.split('\n').filter(line => /^(?:!\[P|\[P)/.test(titleOf(line)));
    const entries = candidates.length ? candidates : body.includes('<!-- codex-review-receipt:v1 -->') ? [] : [body];
    return entries.map(body => ({ ...r, body, original_commit_id: r.commit_id }));
  });
  let verdict = evaluate({ sha, comments, findings: [...findings, ...bodyFindings] });
  if (bodies.some(r => r.state === 'CHANGES_REQUESTED')) {
    verdict = result('failure', 'Codex requested changes on the latest commit');
  }
  return verdict;
}

const SHA = /^[0-9a-f]{40}$/;
const QUEUE_QUERY = `query($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) {
    mergeQueue(branch: "main") { entries(first: 100) { nodes { position headCommit { oid } pullRequest { number headRefOid } } } }
  }
}`;

// The group's PRs are the queue entries up to and including the one whose
// group commit is `sha`. Returns undefined when no entry has that commit
// (the caller may fall back) and null when the entries are malformed.
export function membersFromQueue(nodes, sha) {
  if (!Array.isArray(nodes)) return undefined;
  if (!nodes.every(e => Number.isSafeInteger(e?.position))) return null;
  const entries = [...nodes].sort((a, b) => a.position - b.position);
  const end = entries.findIndex(e => e.headCommit?.oid === sha);
  if (end < 0) return undefined;
  if (new Set(entries.map(e => e.position)).size !== entries.length) return null;
  const members = entries.slice(0, end + 1).map(e => ({ number: e.pullRequest?.number, head: e.pullRequest?.headRefOid }));
  const valid = members.every(m => Number.isSafeInteger(m.number) && m.number > 0 && SHA.test(m.head ?? ''));
  return valid && new Set(members.map(m => m.number)).size === members.length ? members : null;
}

// Fallback: every commit of main...group must be a squash commit titled "... (#N)".
// The queued head is unknown here, so `head` is null. Returns null unless every commit maps.
export function membersFromCompare(compare) {
  const commits = compare?.commits;
  if (compare?.status !== 'ahead' || !Array.isArray(commits) || commits.length === 0 ||
      compare.total_commits !== commits.length) return null;
  const numbers = commits.map(c => Number((c.commit?.message || '').split('\n')[0].match(/\(#(\d+)\)$/)?.[1]));
  if (!numbers.every(n => Number.isSafeInteger(n) && n > 0) || new Set(numbers).size !== numbers.length) return null;
  return numbers.map(number => ({ number, head: null }));
}

const short = description => description.length <= 140 ? description : `${description.slice(0, 139)}…`;

// The group's verdict: success only if every PR in it passes on its queued head.
async function groupVerdict({ github, core, repo, sha }) {
  const queue = await github.graphql(QUEUE_QUERY, { owner: repo.owner, name: repo.repo });
  let members = membersFromQueue(queue?.repository?.mergeQueue?.entries?.nodes, sha);
  if (members === undefined) {
    core.info('Group commit not among the queue entries; falling back to the compared commit titles.');
    members = membersFromCompare((await github.rest.repos.compareCommits({ ...repo, base: 'main', head: sha, per_page: 100 })).data);
  }
  if (!members) return result('failure', 'Could not determine the pull requests in this merge group');
  for (const { number, head: queued } of members) {
    const getPR = async () => (await github.rest.pulls.get({ ...repo, pull_number: number })).data;
    const pr = await getPR();
    const head = queued ?? pr.head.sha;
    if (pr.state !== 'open' || pr.base.ref !== 'main') return result('failure', `#${number} is not an open pull request into main`);
    if (pr.head.sha !== head) return result('failure', `#${number} head changed after it was queued`);
    const verdict = await assess({ github, repo, number, sha: head });
    if (verdict.state !== 'success') return result('failure', `#${number} ${verdict.state}: ${verdict.description}`);
    const latest = await getPR();
    if (latest.head.sha !== head || latest.state !== 'open') return result('failure', `#${number} changed during evaluation`);
  }
  return result('success', `Every pull request in the group passes: ${members.map(m => `#${m.number}`).join(' ')}`);
}

// merge_group: post one verdict on the group commit, never on a PR head.
async function runMergeGroup({ github, context, core }) {
  const repo = context.repo;
  const group = context.payload.merge_group;
  const sha = group?.head_sha;
  if (!SHA.test(sha ?? '')) throw new Error('A merge group head SHA is required');
  if (group.base_ref !== 'refs/heads/main') return;
  const publish = async verdict => github.rest.repos.createCommitStatus({
    ...repo, sha, context: CONTEXT, ...verdict, description: short(verdict.description),
    target_url: `${context.serverUrl}/${repo.owner}/${repo.repo}/actions/runs/${context.runId}`,
  });
  await publish(result('pending', 'Checking every pull request in the merge group'));
  try {
    const verdict = await groupVerdict({ github, core, repo, sha });
    await publish(verdict);
    await core.summary.addHeading(CONTEXT).addRaw(`Merge group ${sha}\n\n${verdict.state}: ${verdict.description}\n`).write();
    core.info(`${verdict.state}: ${verdict.description}`);
  } catch (error) {
    await publish(result('error', 'Could not verify the merge group; rerun the gate'));
    throw error;
  }
}

export async function run({ github, context, core }) {
  if (context.eventName === 'merge_group') return runMergeGroup({ github, context, core });
  const repo = context.repo;
  const number = Number(context.payload.pull_request?.number || context.payload.issue?.number || context.payload.inputs?.pr_number);
  if (!Number.isSafeInteger(number) || number <= 0) throw new Error('A valid PR number is required');
  const getPR = async () => (await github.rest.pulls.get({ ...repo, pull_number: number })).data;
  const pr = await getPR();
  if (pr.state !== 'open' || pr.base.ref !== 'main') return;
  const sha = pr.head.sha;
  const publish = async verdict => github.rest.repos.createCommitStatus({
    ...repo, sha, context: CONTEXT, ...verdict,
    target_url: `${context.serverUrl}/${repo.owner}/${repo.repo}/actions/runs/${context.runId}`,
  });
  // Revoke a previous success before reading APIs; API failures never preserve a green result.
  await publish(result('pending', 'Checking the latest Codex review'));
  try {
    const verdict = await assess({ github, repo, number, sha });
    const latest = await getPR();
    if (latest.head.sha !== sha || latest.state !== 'open') {
      core.info('PR changed during evaluation; leave the old SHA pending. New events evaluate the new head.');
      return;
    }
    await publish(verdict);
    await core.summary.addHeading(CONTEXT).addRaw(`PR #${number} · ${sha}\n\n${verdict.state}: ${verdict.description}\n`).write();
    core.info(`${verdict.state}: ${verdict.description}`);
  } catch (error) {
    await publish(result('error', 'Could not verify Codex review; rerun the gate'));
    throw error;
  }
}

