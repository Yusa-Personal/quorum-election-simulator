#!/usr/bin/env node
// PreToolUse hook for unattended runs (docs/night-runner.md). Reads the tool
// call as JSON on stdin. Exits 2 with one line on stderr to refuse the call,
// and 0 to allow it. It refuses a merge tool call, a command that names the
// REST merge path, and a `git push` that forces, uses `--mirror` or `--all`,
// or whose destination is `main` or `preview/main`. A command built to avoid these patterns
// passes.
import { readFileSync } from 'node:fs';

const PROTECTED = new Set(['main', 'preview/main']);
const MERGE_PATH = /pulls\/[^/\s]+\/merge/;

// Splits a shell command into simple commands, each a list of words. Handles
// quotes and backslashes; operators and parentheses end a simple command.
function simpleCommands(text) {
  const commands = [];
  let words = [];
  let word = null;
  const endWord = () => {
    if (word !== null) words.push(word);
    word = null;
  };
  const endCommand = () => {
    endWord();
    if (words.length > 0) commands.push(words);
    words = [];
  };
  for (let i = 0; i < text.length; i += 1) {
    const c = text[i];
    if (c === "'") {
      const close = text.indexOf("'", i + 1);
      const end = close === -1 ? text.length : close;
      word = (word ?? '') + text.slice(i + 1, end);
      i = end;
    } else if (c === '"') {
      let j = i + 1;
      let part = '';
      while (j < text.length && text[j] !== '"') {
        if (text[j] === '\\' && j + 1 < text.length) j += 1;
        part += text[j];
        j += 1;
      }
      word = (word ?? '') + part;
      i = j;
    } else if (c === '\\' && i + 1 < text.length) {
      if (text[i + 1] !== '\n') word = (word ?? '') + text[i + 1];
      i += 1;
    } else if (/\s/.test(c) && c !== '\n') {
      endWord();
    } else if (c === '\n' || ';&|()`'.includes(c)) {
      endCommand();
    } else {
      word = (word ?? '') + c;
    }
  }
  endCommand();
  return commands;
}

// The arguments after `push` when a simple command runs `git push`, else null.
function pushArgs(words) {
  const at = words.findIndex((w) => w === 'git' || w.endsWith('/git'));
  if (at === -1) return null;
  let i = at + 1;
  while (i < words.length && words[i].startsWith('-')) {
    i += words[i] === '-C' || words[i] === '-c' ? 2 : 1;
  }
  return words[i] === 'push' ? words.slice(i + 1) : null;
}

const branchOf = (ref) => ref.replace(/^\+/, '').replace(/^refs\/heads\//, '');

// Why a `git push` with these arguments is refused, or null.
function pushRefusal(args) {
  for (const arg of args) {
    if (arg === '--mirror' || arg === '--all') return `git push refused: ${arg}`;
    if (/^--force(-with-lease)?(=.*)?$/.test(arg) || /^-[A-Za-z]*f[A-Za-z]*$/.test(arg) || arg.startsWith('+')) {
      return `git push refused: force push (${arg})`;
    }
    const colon = arg.indexOf(':');
    const destination = colon === -1 ? arg : arg.slice(colon + 1);
    if (PROTECTED.has(branchOf(destination))) return `git push refused: destination ${branchOf(destination)}`;
  }
  return null;
}

function refusal(call) {
  if (typeof call?.tool_name !== 'string') return 'malformed tool call';
  if (call.tool_name.endsWith('__merge_pull_request')) return `merge tool refused: ${call.tool_name}`;
  if (call.tool_name !== 'Bash') return null;
  const command = call.tool_input?.command;
  if (typeof command !== 'string') return 'malformed Bash call';
  if (MERGE_PATH.test(command)) return 'command refused: it names a pull request merge path';
  for (const words of simpleCommands(command)) {
    const args = pushArgs(words);
    const reason = args === null ? null : pushRefusal(args);
    if (reason !== null) return reason;
  }
  return null;
}

let reason;
try {
  reason = refusal(JSON.parse(readFileSync(0, 'utf8')));
} catch (error) {
  reason = `hook failed: ${error.message}`;
}
if (reason !== null) {
  process.stderr.write(`${reason.replace(/\s+/g, ' ')}\n`);
  process.exit(2);
}
process.exit(0);
