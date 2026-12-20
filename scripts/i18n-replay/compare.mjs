// Compares two captures written by replay.mjs. Whole values are compared; nothing is masked.
//
//   node scripts/i18n-replay/compare.mjs <a.json> <b.json>
//
// Prints "identical" and exits 0, or prints each differing path with both values and exits 1.
import { readFileSync } from 'node:fs';

const [a, b] = process.argv.slice(2).map((f) => JSON.parse(readFileSync(f, 'utf8')));
if (!a || !b) throw new Error('usage: compare.mjs <a.json> <b.json>');

const diffs = [];
const walk = (x, y, path) => {
  if (x !== null && y !== null && typeof x === 'object' && typeof y === 'object') {
    for (const k of new Set([...Object.keys(x), ...Object.keys(y)])) walk(x[k], y[k], `${path}.${k}`);
  } else if (x !== y) {
    diffs.push({ path, a: x, b: y });
  }
};
walk(a, b, '$');

if (diffs.length === 0) {
  console.log('identical');
} else {
  for (const d of diffs) console.log(`${d.path}\n  a: ${JSON.stringify(d.a)}\n  b: ${JSON.stringify(d.b)}`);
  process.exitCode = 1;
}
