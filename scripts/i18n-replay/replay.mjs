// Replays the recorded event sequence (events.json) into the real page with a fake
// simulation and writes what the page shows at each checkpoint. Nothing under web/ changes:
// the wasm module and its loader are answered by page.route, and window.quorumSim is a fake
// installed by an init script that delivers events only when this script says so.
//
//   node scripts/i18n-replay/replay.mjs <out.json> [url] [events.json]
//
// Compare two captures with compare.mjs. See README.md.
import { createRequire } from 'node:module';
import { readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import assert from 'node:assert/strict';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const out = process.argv[2];
if (!out) throw new Error('usage: replay.mjs <out.json> [url] [events.json]');
const url = process.argv[3] ?? 'http://127.0.0.1:18950/?members=5&slowmo=3';
const recording = JSON.parse(readFileSync(process.argv[4] ?? fileURLToPath(new URL('events.json', import.meta.url)), 'utf8'));
const TIMEOUT = 90_000;

// The smallest valid WebAssembly module: magic number and version.
const EMPTY_WASM = Buffer.from([0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00]);
// Stands in for Go's wasm_exec.js: run() announces the API as the Go program would.
const STUB_GO = `window.Go = class {
  constructor() { this.importObject = {}; }
  run() { window.dispatchEvent(new Event("quorumsim-ready")); return new Promise(() => {}); }
};`;

const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  page.setDefaultTimeout(TIMEOUT);
  await page.route('**/wasm/quorum.wasm', (route) => route.fulfill({ status: 200, contentType: 'application/wasm', body: EMPTY_WASM }));
  await page.route('**/wasm/wasm_exec.js', (route) => route.fulfill({ status: 200, contentType: 'text/javascript', body: STUB_GO }));
  await page.addInitScript(() => {
    const calls = [];
    let onEvent = null;
    const record = (name) => (...args) => calls.push({ name, args });
    window.__replay = {
      calls,
      started: () => onEvent !== null,
      deliver: (events) => events.forEach((json) => onEvent(json)),
    };
    window.quorumSim = {
      start(opts, cb) {
        calls.push({ name: 'start', args: [opts] });
        onEvent = cb;
      },
      kill: record('kill'),
      restart: record('restart'),
      pause: record('pause'),
      resume: record('resume'),
      setTimeScale: record('setTimeScale'),
      setAutoSlow: record('setAutoSlow'),
      splitVote: record('splitVote'),
    };
  });
  await page.goto(url);
  await page.waitForFunction(() => window.__replay.started(), null, { timeout: TIMEOUT });

  const frames = () => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  const capture = () =>
    page.evaluate(() => {
      const hud = document.getElementById('hud');
      const attrs = [...hud.querySelectorAll('*')]
        .filter((el) => el.hasAttribute('title') || el.hasAttribute('aria-label'))
        .map((el) => ({
          tag: el.tagName.toLowerCase(),
          class: el.getAttribute('class'),
          title: el.getAttribute('title'),
          ariaLabel: el.getAttribute('aria-label'),
        }));
      return {
        titleCard: hud.querySelector('.title-card').innerHTML,
        legend: hud.querySelector('.legend').innerHTML,
        feed: hud.querySelector('.feed').textContent,
        attrs,
        memberLabels: [...document.querySelectorAll('.member-label')].map((el) => ({ text: el.textContent, title: el.title })),
      };
    });

  const members = JSON.parse(recording.checkpoints[0].events.find((e) => JSON.parse(e).type === 'quorum_started')).members;
  const result = [];
  for (const cp of recording.checkpoints) {
    if (cp.click) {
      const before = await page.evaluate(() => window.__replay.calls.length);
      await page.click(`[data-action="${cp.click}"]`);
      const made = await page.evaluate((n) => window.__replay.calls.slice(n), before);
      assert.deepEqual(made, [cp.expectCall], `${cp.name}: the click should call ${cp.expectCall.name}`);
    }
    await page.evaluate((events) => window.__replay.deliver(events), cp.events);
    // The labels exist once the cat model has loaded and the cast is built.
    await page.waitForFunction((n) => document.querySelectorAll('.member-label').length === n, members, { timeout: TIMEOUT });
    await frames();
    result.push({ checkpoint: cp.name, ...(await capture()) });
  }
  writeFileSync(out, JSON.stringify(result, null, 2) + '\n');
  console.log(`captured ${result.length} checkpoints to ${out}`);
} finally {
  await browser.close();
}
