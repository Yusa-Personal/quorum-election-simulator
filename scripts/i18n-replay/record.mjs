// Records one event sequence from the real WebAssembly simulation and writes it as
// checkpoints for replay.mjs. Run it once against a build of main; see README.md.
//
//   node scripts/i18n-replay/record.mjs [url] [out.json]
//
// The page runs the real quorum.wasm with 5 members at timeScale 3. An init script wraps
// window.quorumSim when the Go program registers it, so every event string passed to the
// page's callback is also logged here, in order, together with the harness's own clicks.
import { createRequire } from 'node:module';
import { writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const url = process.argv[2] ?? 'http://127.0.0.1:18950/?members=5&slowmo=3';
const out = process.argv[3] ?? fileURLToPath(new URL('events.json', import.meta.url));
const TIMEOUT = 90_000;
// Waiting on the live simulation: an election can take several terms on a slow renderer.
const SIM_TIMEOUT = 300_000;

const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  page.setDefaultTimeout(TIMEOUT);
  await page.addInitScript(() => {
    const log = [];
    window.__recorded = log;
    let api;
    Object.defineProperty(window, 'quorumSim', {
      configurable: true,
      get: () => api,
      set: (real) => {
        api = {
          ...real,
          start(opts, onEvent) {
            real.start(opts, (json) => {
              log.push({ event: json });
              onEvent(json);
            });
          },
          kill(id) {
            log.push({ call: 'kill', args: [id] });
            real.kill(id);
          },
          pause() {
            log.push({ call: 'pause', args: [] });
            real.pause();
          },
        };
      },
    });
  });
  await page.goto(url);

  const waitFor = (pred, arg) => page.waitForFunction(pred, arg, { timeout: SIM_TIMEOUT, polling: 50 });
  const parsed = () => page.evaluate(() => window.__recorded.map((r) => (r.event ? JSON.parse(r.event) : r)));

  // The first leader of the round.
  await waitFor(() => window.__recorded.some((r) => r.event && JSON.parse(r.event).type === 'became_leader'));
  const first = (await parsed()).find((e) => e.type === 'became_leader');
  await page.click('[data-action="kill-leader"]:not([disabled])');
  // That leader's stop, then the next election's winner.
  await waitFor((id) => {
    const evs = window.__recorded.map((r) => (r.event ? JSON.parse(r.event) : r));
    const stop = evs.findIndex((e) => e.type === 'stopped' && e.member === id);
    return stop >= 0 && evs.slice(stop).some((e) => e.type === 'became_leader');
  }, first.member);
  await page.click('[data-action="pause"]');
  await waitFor(() => window.__recorded.some((r) => r.event && JSON.parse(r.event).type === 'clock' && JSON.parse(r.event).paused));
  const log = await page.evaluate(() => window.__recorded.slice());

  // Split into checkpoints. Each event keeps the exact string the simulation produced.
  const ev = (r) => (r.event ? JSON.parse(r.event) : null);
  const idx = (from, pred) => {
    for (let i = from; i < log.length; i++) if (pred(log[i], ev(log[i]))) return i;
    throw new Error('recording incomplete');
  };
  const started = idx(0, (_, e) => e?.type === 'quorum_started');
  const firstElection = idx(started + 1, (_, e) => e?.type === 'election_started');
  const firstLeader = idx(firstElection, (_, e) => e?.type === 'became_leader');
  const killCall = idx(firstLeader, (r) => r.call === 'kill');
  const stop = idx(killCall, (_, e) => e?.type === 'stopped' && e.member === first.member);
  const nextLeader = idx(stop, (_, e) => e?.type === 'became_leader');
  const pauseCall = idx(nextLeader, (r) => r.call === 'pause');
  const pausedClock = idx(pauseCall, (_, e) => e?.type === 'clock' && e.paused);
  const events = (a, b) => log.slice(a, b).filter((r) => r.event).map((r) => r.event);
  const halted = log.findIndex((r) => ev(r)?.type === 'halted');

  const checkpoints = [
    { name: 'round', events: events(0, started + 1) },
    { name: 'election', events: events(started + 1, firstLeader) },
    { name: 'leader', events: events(firstLeader, killCall) },
    { name: 'kill-leader', click: 'kill-leader', expectCall: { name: 'kill', args: [first.member] }, events: events(killCall, nextLeader + 1) },
    { name: 'pause', click: 'pause', expectCall: { name: 'pause', args: [] }, events: events(nextLeader + 1, pausedClock + 1) },
  ];
  const doc = {
    recorded: 'main, real quorum.wasm, 5 members, timeScale 3',
    url,
    halted: halted >= 0 ? 'reached' : 'not reached in this recording',
    checkpoints,
  };
  writeFileSync(out, JSON.stringify(doc, null, 2) + '\n');
  console.log(`wrote ${checkpoints.map((c) => `${c.name}:${c.events.length}`).join(' ')}; halted ${doc.halted}`);
} finally {
  await browser.close();
}
