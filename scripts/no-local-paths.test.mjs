import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

// AGENTS.md, "Public repository": a committed document must not contain an
// absolute path that reveals the local account. A document is a tracked
// Markdown file.

// The start of an absolute path whose next segment is an account name.
const HOMES = [
  ['a Windows home directory', String.raw`[A-Za-z]:[\\/]+[Uu][Ss][Ee][Rr][Ss][\\/]+`],
  ['a Windows home directory under WSL', '(?<!/)/+mnt/+[a-z]/+[Uu][Ss][Ee][Rr][Ss]/+'],
  ['a macOS home directory', '(?<!/)/+Users/+'],
  ['a Linux home directory', '(?<!/)/+home/+'],
];
// A path is absolute unless it continues a longer path or a URL: `web/home/x`,
// `example.org/home/x`, `~/home/x`, `${ROOT}/home/x`, `<checkout>/home/x`.
// A one-letter option glued to its argument, `-I/home/x`, continues nothing.
const CONTINUES = String.raw`(?<!(?<!\w)-)\w|[.~}]|<[^<>\s]*>`;
const START = new RegExp(`(?<!${CONTINUES})(?:${HOMES.map(([, source]) => `(${source})`).join('|')})`, 'g');
// Something is named unless the path stops here: "files under `/home/`."
const NAMED = /^[^\s/\\`'".,;:)]/;

// The only text that may stand where the account name would be. There is no
// inline escape for a document: an exception is a new line here, with a reason.
const PLACEHOLDERS = [
  '<user>', // names no account; AGENTS.md writes the rule with it
];

// Returns the line and the kind of each such path, never the path itself: the
// result is printed in public CI logs.
function findLocalPaths(text) {
  const found = [];
  text.split('\n').forEach((line, i) => {
    for (const m of line.matchAll(START)) {
      const rest = line.slice(m.index + m[0].length);
      if (!NAMED.test(rest) || PLACEHOLDERS.some((p) => rest.startsWith(p))) continue;
      found.push({ line: i + 1, kind: HOMES[m.slice(1).findIndex((group) => group !== undefined)][0] });
    }
  });
  return found;
}

test('findLocalPaths reports each form of a home directory with an account name', () => {
  const kinds = (text) => findLocalPaths(text).map((f) => f.kind);
  assert.deepEqual(kinds('built in /home/alice/project'), ['a Linux home directory']);
  assert.deepEqual(kinds('open file:///home/alice'), ['a Linux home directory']);
  assert.deepEqual(kinds('`/Users/alice/notes.md`'), ['a macOS home directory']);
  assert.deepEqual(kinds(String.raw`C:\Users\alice\notes.md`), ['a Windows home directory']);
  assert.deepEqual(kinds(String.raw`"c:\\users\\alice"`), ['a Windows home directory']);
  assert.deepEqual(kinds('C:/Users/alice/notes.md'), ['a Windows home directory']);
  assert.deepEqual(kinds(String.raw`C:\USERS\alice`), ['a Windows home directory']);
  assert.deepEqual(kinds('/mnt/c/Users/alice/notes.md'), ['a Windows home directory under WSL']);
  assert.deepEqual(kinds('/home//alice/project'), ['a Linux home directory']);
  assert.deepEqual(kinds('make >/home/alice/log 2>&1'), ['a Linux home directory']);
  assert.deepEqual(kinds('cc -I/home/alice/include'), ['a Linux home directory']);
  assert.deepEqual(kinds('`-I/home/alice/include` and (-L/home/alice/lib)'), ['a Linux home directory', 'a Linux home directory']);
  assert.deepEqual(kinds('--prefix=/home/alice'), ['a Linux home directory']);
  assert.deepEqual(findLocalPaths('first line\n/home/alice and /Users/alice\n'), [
    { line: 2, kind: 'a Linux home directory' },
    { line: 2, kind: 'a macOS home directory' },
  ]);
});

test('findLocalPaths allows the placeholder and paths that name no account', () => {
  const allowed = [
    '`/home/<user>/...`',
    '/Users/<user>/notes.md',
    String.raw`C:\Users\<user>\notes.md`,
    '/mnt/c/Users/<user>/notes.md',
    '~/project and $HOME/project',
    'docs/decisions.md',
    'web/home/index.ts',
    'web-I/home/index.ts',
    'https://example.org/home/alice',
    '<checkout>/home/cache and ${ROOT}/home/cache',
    'files under `/home/`.',
    '/home/...',
  ];
  for (const text of allowed) assert.deepEqual(findLocalPaths(text), [], text);
  // CPU time, so a runner that pauses the process does not fail this.
  const before = process.cpuUsage();
  findLocalPaths(`${'/'.repeat(50000)}home`);
  assert.ok(process.cpuUsage(before).user < 1_000_000, 'a long run of slashes is scanned in linear time');
});

// Throws when a document has such a path. `documents` is a list of [file, text].
function assertNoLocalPaths(documents) {
  const violations = documents.flatMap(([file, text]) =>
    findLocalPaths(text).map((f) => `${file}:${f.line}: ${f.kind}`));
  assert.deepEqual(violations, [], [
    'absolute paths that reveal a local account (AGENTS.md, "Public repository"):',
    ...violations,
    'Replace each with a repo-relative path, `~/...`, a neutral description or the placeholder `<user>`.',
  ].join('\n'));
}

test('a document with such a path fails, and the failure does not print the path', () => {
  assert.doesNotThrow(() => assertNoLocalPaths([['docs/a.md', 'see `~/project`']]));
  assert.throws(
    () => assertNoLocalPaths([['docs/a.md', 'intro\nbuilt in /home/alice/project']]),
    (err) => err.message.includes('docs/a.md:2: a Linux home directory') && !/alice/.test(err.message),
  );
});

test('no tracked Markdown file has an absolute path that reveals a local account', () => {
  const root = fileURLToPath(new URL('..', import.meta.url));
  const tracked = execFileSync('git', ['ls-files', '-z'], { cwd: root, encoding: 'utf8' }).split('\0');
  const documents = tracked.filter((file) => /\.(md|markdown)$/i.test(file) && existsSync(join(root, file)));
  assert.notEqual(documents.length, 0, 'git ls-files listed no Markdown file');
  assertNoLocalPaths(documents.map((file) => [file, readFileSync(join(root, file), 'utf8')]));
});
