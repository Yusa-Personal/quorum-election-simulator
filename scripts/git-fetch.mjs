// Git helpers for the rule tests in scripts/. `node --test` runs test files in
// parallel, and two fetches into a shallow checkout contend for
// .git/shallow.lock, so a fetch that finds a lock held waits and tries again.
import { execFileSync } from 'node:child_process';

export function fetchCommit(sha, cwd = undefined, tries = 40) {
  for (let attempt = 1; ; attempt += 1) {
    try {
      execFileSync('git', ['fetch', '--quiet', '--no-tags', '--depth=1', 'origin', sha], { cwd, stdio: 'pipe' });
      return;
    } catch (error) {
      const stderr = String(error.stderr ?? '');
      if (attempt >= tries || !/Unable to create .*\.lock/.test(stderr)) throw error;
      Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 250);
    }
  }
}

// The bytes of a file at a commit. Node's default output limit of 1 MiB is
// smaller than many screenshots, so allow one of a 1280 px wide page at a
// device pixel ratio of 3.
export const readBlob = (sha, path, cwd = undefined) =>
  execFileSync('git', ['cat-file', 'blob', `${sha}:${path}`], { cwd, maxBuffer: 64 * 1024 * 1024 });
