import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fetchCommit, readBlob } from './git-fetch.mjs';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';

// docs/night-runner.md section 4.5: a night run's pull request that changes the
// page shows the result in its body. The run commits its screenshots in one
// commit of the branch, removes them in the next, and links them at the first
// commit, so they stay viewable without landing on main. This check runs in
// the pull request job of a `claude/item-<id>` branch, and before that on the
// body file that the run names in PR_BODY_FILE; elsewhere it has no pull
// request body to read and passes.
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

// A cloud session's way to GitHub rewrites each URL of 150 characters or more
// in a body it posts, and the image is then no image any more.
export const MAX_URL = 149;

// The body's `## Screenshots` section.
const section = (body) => /^## Screenshots[ \t]*\r?\n([\s\S]*?)(?=^## |(?![\s\S]))/m.exec(body ?? '')?.[1] ?? '';

// What is wrong with a body that is not posted yet: an image URL that would
// be rewritten.
export const tooLong = (body) =>
  [...section(body).matchAll(IMAGE)]
    .filter(([, , url]) => url.length > MAX_URL)
    .map(([, alt, url]) => `${alt}: the URL has ${url.length} characters, more than ${MAX_URL} (${RULE})`);

// The images of that section: alt text, commit and path.
export function screenshots(body) {
  return [...section(body).matchAll(IMAGE)].flatMap(([, alt, url]) => {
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

const PNG_SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

// The width in pixels of a PNG image, from its IHDR chunk, or null when the
// bytes are not a PNG image.
export function pngWidth(bytes) {
  if (bytes.length < 24 || !bytes.subarray(0, 8).equals(PNG_SIGNATURE)) return null;
  if (bytes.subarray(12, 16).toString('latin1') !== 'IHDR') return null;
  return bytes.readUInt32BE(16);
}

// What is wrong with one linked image: it must be a PNG whose width is the
// width its alt text names, times a device pixel ratio of 1, 2 or 3.
// `type` is what `git cat-file -t` says the linked path is in its commit.
export function imageProblem({ alt, path }, bytes, type = 'blob') {
  if (type !== 'blob') return `${path}: a ${type}, not a file (${RULE})`;
  const named = WIDTHS.find((width) => alt.split(/[^A-Za-z0-9-]+/).includes(width));
  const width = pngWidth(bytes);
  if (width === null) return `${path}: not a PNG image (${RULE})`;
  if (named !== undefined && ![1, 2, 3].some((ratio) => width === Number(named) * ratio)) {
    return `${path}: ${width} px wide, not ${named} px at a device pixel ratio of 1, 2 or 3 (${RULE})`;
  }
  return null;
}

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

// A PNG header with the given width: signature, then the IHDR chunk's length,
// type, width and height. pngWidth reads no further.
function png(width) {
  const header = Buffer.alloc(24);
  PNG_SIGNATURE.copy(header, 0);
  header.writeUInt32BE(13, 8);
  header.write('IHDR', 12, 'latin1');
  header.writeUInt32BE(width, 16);
  header.writeUInt32BE(800, 20);
  return header;
}

test('imageProblem accepts a PNG at the named width and rejects anything else', () => {
  const shot = { alt: '375 zh-Hant', path: 'docs/screenshots/x/375-zh.png' };
  assert.equal(imageProblem(shot, png(375)), null);
  assert.equal(imageProblem(shot, png(750)), null);
  assert.equal(imageProblem({ ...shot, alt: '1280 en' }, png(1280)), null);
  // A text file, such as README.md, linked as a screenshot.
  assert.match(imageProblem(shot, Buffer.from('# Quorum election simulator\n')), /not a PNG image/);
  assert.match(imageProblem(shot, png(1280)), /1280 px wide, not 375 px/);
  assert.match(imageProblem({ ...shot, alt: '1280 en' }, png(375)), /375 px wide, not 1280 px/);
  // A directory linked as a screenshot.
  assert.match(imageProblem({ ...shot, path: 'docs' }, Buffer.alloc(0), 'tree'), /a tree, not a file/);
});

test('four PNG screenshots at the named widths pass, and four links to readme.md do not', () => {
  const sha = 'b'.repeat(40);
  const shots = ['375 zh-Hant', '375 en', '1280 zh-Hant', '1280 en'];
  const url = (path) => `https://raw.githubusercontent.com/${REPO}/${sha}/${path}`;
  const body = (path) => ['## Screenshots', ...shots.map((alt, i) => `![${alt}](${url(path(alt, i))})`), ''].join('\n');
  const good = body((alt, i) => `docs/screenshots/x/${i}.png`);
  assert.deepEqual(missing('M\tweb/src/ui/hud.ts', good), []);
  const read = (alt) => png(Number(alt.split(' ')[0]));
  assert.deepEqual(screenshots(good).map((shot) => imageProblem(shot, read(shot.alt))), [null, null, null, null]);
  const readme = body(() => 'readme.md');
  assert.deepEqual(missing('M\tweb/src/ui/hud.ts', readme), []);
  const text = Buffer.from('# Quorum\n');
  assert.ok(screenshots(readme).every((shot) => /not a PNG image/.test(imageProblem(shot, text))));
});

test('tooLong names each image whose URL has 150 characters or more', () => {
  const url = (length) => `https://github.com/${REPO}/raw/${'a'.repeat(40)}/`.padEnd(length - 4, 'x') + '.png';
  const body = ['## Screenshots', `![375 en](${url(149)})`, `![1280 en](${url(150)})`, '', '## Run', `![run](${url(200)})`].join('\n');
  assert.deepEqual(tooLong(body).map((problem) => problem.slice(0, 35)), ['1280 en: the URL has 150 characters']);
});

test('a screenshot linked as section 4.5 writes it is counted and short enough', () => {
  const files = WIDTHS.flatMap((width) => LANGUAGES.map((language) => [width, language]));
  const body = ['## Screenshots', ...files.map(([width, language]) =>
    `![${width} ${language} settings open](https://github.com/${REPO}/raw/${'a'.repeat(40)}/docs/screenshots/${width}-${language}-99.png)`)].join('\n');
  assert.deepEqual(missing('M\tweb/index.html', body), []);
  assert.deepEqual(tooLong(body), []);
});

// Each linked image is a PNG file of its commit, as wide as its alt text says.
function checkImages(body) {
  for (const shot of screenshots(body)) {
    const type = git('cat-file', '-t', `${shot.sha}:${shot.path}`);
    const bytes = type === 'blob' ? readBlob(shot.sha, shot.path) : Buffer.alloc(0);
    assert.equal(imageProblem(shot, bytes, type), null);
  }
}

// What a run calls before it opens the pull request, on the body it will post.
test('the body in PR_BODY_FILE shows the page this branch changes', () => {
  const file = process.env.PR_BODY_FILE;
  if (!file) return;
  const body = readFileSync(file, 'utf8');
  assert.deepEqual(missing(git('diff', '--name-status', '--no-renames', 'origin/main...HEAD'), body), []);
  assert.deepEqual(tooLong(body), []);
  checkImages(body);
});

test('this pull request shows the page it changes', { timeout: 60_000 }, () => {
  const eventPath = process.env.GITHUB_EVENT_PATH;
  if (!eventPath) return;
  const pull = JSON.parse(readFileSync(eventPath, 'utf8')).pull_request;
  if (!pull || !ITEM_BRANCH.test(pull.head?.ref ?? '')) return;
  // HEAD is GitHub's merge commit; its first parent is the base.
  const parent = /^parent (\w+)$/m.exec(git('cat-file', '-p', 'HEAD'))?.[1];
  if (parent === undefined) throw new Error('HEAD has no parent, so the base of this pull request is unknown');
  fetchCommit(parent);
  assert.deepEqual(missing(git('diff', '--name-status', '--no-renames', parent, 'HEAD'), pull.body), []);
  for (const { sha } of screenshots(pull.body)) fetchCommit(sha);
  checkImages(pull.body);
});
