import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';

// docs/night-runner.md section 4.5: a night run's pull request that changes the
// page shows the result in its body. The run commits its screenshots in one
// commit of the branch, removes them in the next, and links them at the first
// commit, so they stay viewable without landing on main. This check runs in
// the pull request job of a `claude/item-<id>` branch; elsewhere it has no
// pull request body to read and passes.
const RULE = 'docs/night-runner.md section 4.5';
const ITEM_BRANCH = /^claude\/item-([a-z0-9-]+)$/;
const REPO = 'Yusa-Personal/quorum-election-simulator';
export const WIDTHS = ['375', '1280'];
export const LANGUAGES = ['zh-Hant', 'en'];

// A file whose change can change what the page shows: anything under web/src/
// except tests, and the HTML pages at the top of web/.
export const changesPage = (file) =>
  (file.startsWith('web/src/') && !/\.test\.(mjs|js|ts)$/.test(file)) || /^web\/[^/]+\.html$/.test(file);

const IMAGE = /!\[([^\]]*)\]\((https:\/\/[^)\s]+)\)/g;
const LINK = new RegExp(
  `^https://(?:raw\\.githubusercontent\\.com/${REPO}/([0-9a-f]{40})/|github\\.com/${REPO}/(?:blob|raw)/([0-9a-f]{40})/)([^?#]+)(?:\\?raw=true)?$`,
);

// The images of the body's `## Screenshots` section: alt text, commit and path.
export function screenshots(body) {
  const section = /^## Screenshots[ \t]*\r?\n([\s\S]*?)(?=^## |(?![\s\S]))/m.exec(body ?? '')?.[1] ?? '';
  return [...section.matchAll(IMAGE)].flatMap(([, alt, url]) => {
    const m = LINK.exec(url);
    return m ? [{ alt, sha: m[1] ?? m[2], path: decodeURIComponent(m[3]) }] : [];
  });
}

// What is missing: one image per width and language, named in its alt text.
export function missing(changes, body) {
  const page = changes
    .split('\n')
    .map((line) => line.split('\t'))
    .some(([status, file]) => status !== undefined && file !== undefined && changesPage(file));
  if (!page) return [];
  const shots = screenshots(body);
  const words = (alt) => alt.split(/[^A-Za-z0-9-]+/);
  return WIDTHS.flatMap((width) =>
    LANGUAGES.filter((language) => !shots.some(({ alt }) => words(alt).includes(width) && words(alt).includes(language)))
      .map((language) => `no screenshot at ${width} px in ${language} under ## Screenshots, linked at a commit of this repository (${RULE})`),
  );
}

const git = (...args) => execFileSync('git', args, { encoding: 'utf8' }).trim();

test('missing asks for each width and language when the page changes', () => {
  const sha = 'a'.repeat(40);
  const url = (name) => `https://raw.githubusercontent.com/${REPO}/${sha}/docs/screenshots/x/${name}.png`;
  const full = [
    '## Outcome', 'done', '', '## Screenshots',
    `![375 zh-Hant](${url('375-zh')})`, `![375 en](${url('375-en')})`,
    `![1280 zh-Hant](${url('1280-zh')})`, `![1280 en](https://github.com/${REPO}/blob/${sha}/docs/screenshots/x/1280-en.png?raw=true)`,
    '', '## Run', '',
  ].join('\n');
  assert.deepEqual(missing('M\tweb/src/ui/hud.ts', full), []);
  assert.deepEqual(missing('M\tinternal/core/quorum.go\nM\tweb/src/ui/hud.test.ts', ''), []);
  assert.equal(missing('M\tweb/index.html', '').length, 4);
  // An image of another repository, or one outside the section, does not count.
  const other = full.replace(`![1280 en](https://github.com/${REPO}`, '![1280 en](https://github.com/someone/else');
  assert.deepEqual(missing('A\tweb/src/x.ts', other).map((m) => m.slice(0, 26)), ['no screenshot at 1280 px i']);
  assert.equal(missing('M\tweb/src/x.ts', full.replace('## Screenshots', '## Pictures')).length, 4);
  assert.deepEqual(screenshots(full)[0], { alt: '375 zh-Hant', sha, path: 'docs/screenshots/x/375-zh.png' });
});

test('this pull request shows the page it changes', { timeout: 60_000 }, () => {
  const eventPath = process.env.GITHUB_EVENT_PATH;
  if (!eventPath) return;
  const pull = JSON.parse(readFileSync(eventPath, 'utf8')).pull_request;
  if (!pull || !ITEM_BRANCH.test(pull.head?.ref ?? '')) return;
  // HEAD is GitHub's merge commit; its first parent is the base.
  const parent = /^parent (\w+)$/m.exec(git('cat-file', '-p', 'HEAD'))?.[1];
  if (parent === undefined) throw new Error('HEAD has no parent, so the base of this pull request is unknown');
  git('fetch', '--quiet', '--no-tags', '--depth=1', 'origin', parent);
  assert.deepEqual(missing(git('diff', '--name-status', '--no-renames', parent, 'HEAD'), pull.body), []);
  // Each linked image is a file of that commit in this repository.
  for (const { sha, path } of screenshots(pull.body)) {
    git('fetch', '--quiet', '--no-tags', '--depth=1', 'origin', sha);
    assert.doesNotThrow(() => git('cat-file', '-e', `${sha}:${path}`), `${path} is not in ${sha} (${RULE})`);
  }
});
