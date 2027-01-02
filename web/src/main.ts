import "./style.css";
import * as THREE from "three";
import { shellCount } from "./scene/coats";
import { DOWN, Mochi, beginCast, lampLight, loadCatModel } from "./scene/mochi";
import { PacketSystem } from "./scene/packets";
import { Sparkles } from "./scene/sparkles";
import { Stage } from "./scene/stage";
import { academy } from "./scenery/academy";
import { standAt, type Theme } from "./scenery/kit";
import { ownView, protocolView } from "./protocols/index";
import { SimClock } from "./sim/clock";
import type { Role, SimEvent } from "./sim/events";
import { ServerSource, WasmSource, type SimSource } from "./sim/source";
import { ClusterState, type MemberState } from "./sim/state";
import { detectLang, getLang, onLangChange, setLang, t, withLang, type Lang } from "./i18n/index";
import { createFpsMeter } from "./ui/fps";
import { Hud } from "./ui/hud";

const params = new URLSearchParams(location.search);

// The language is decided before the HUD is first built, so the page never switches on load.
const LANG_KEY = "quorum.lang";
function savedLang(): string | null {
  try {
    return localStorage.getItem(LANG_KEY);
  } catch {
    return null;
  }
}
function saveLang(lang: Lang) {
  try {
    localStorage.setItem(LANG_KEY, lang);
  } catch {
    // Storage is unavailable or full: the choice holds for this page only.
  }
}
const preferred = navigator.languages?.length ? navigator.languages : [navigator.language];
setLang(detectLang(location.search, savedLang(), preferred));
document.documentElement.lang = getLang();
onLangChange((lang) => (document.documentElement.lang = lang));
/** The 中 / EN button: switch, save the choice, and keep a `lang` parameter in step with it. */
function toggleLang() {
  const next: Lang = getLang() === "en" ? "zh-Hant" : "en";
  setLang(next);
  saveLang(next);
  if (params.has("lang")) history.replaceState(history.state, "", `${location.pathname}${withLang(location.search, next)}${location.hash}`);
}
const wasmMode = import.meta.env.MODE === "wasm";
const timeScale = clampNumber(params.get("slowmo"), 1, 20, 3);
const source: SimSource = wasmMode
  ? new WasmSource({ members: clampNumber(params.get("members"), 1, 9, 5), timeScale, protocol: params.get("protocol") ?? undefined })
  : new ServerSource();

// Ambient occlusion is the costliest pass: only on wide screens with a fine pointer (a cheap
// proxy for a desktop-class GPU, so phones and tablets skip it), and not with ?ao=0.
const ambientOcclusion =
  params.get("ao") !== "0" && window.innerWidth >= 640 && window.matchMedia("(pointer: fine)").matches;
const theme: Theme = academy;
const sceneEl = document.getElementById("scene")!;
/** Matches the phone layout of style.css, where the title card and the dock span the screen. */
const phoneLayout = window.matchMedia("(max-width: 640px)");
/**
 * The gap between the title card and the bottom dock, in which phone screens center the stage.
 * The feed counts at its collapsed height, so expanding it does not move the scene, and the
 * popovers do not count.
 */
function freeBand() {
  if (!phoneLayout.matches) return null;
  const card = document.querySelector(".title-card");
  const feed = document.querySelector(".feed");
  const legendButton = document.querySelector(".corner-btn");
  if (!card || !feed || !legendButton) return null;
  const origin = sceneEl.getBoundingClientRect().top;
  return {
    top: card.getBoundingClientRect().bottom - origin,
    bottom: Math.min(feed.getBoundingClientRect().bottom - collapsedHeight(feed), legendButton.getBoundingClientRect().top) - origin,
  };
}
/** The corner of the title card up to which it covers the scene on wide screens. */
function topCard() {
  const card = document.querySelector(".title-card")?.getBoundingClientRect();
  const origin = sceneEl.getBoundingClientRect();
  return card ? { right: card.right - origin.left, bottom: card.bottom - origin.top } : null;
}
/**
 * Measures a hidden collapsed copy of the feed beside it, so the answer holds also while the
 * feed is open (as after turning a phone from landscape), and the feed's own rows do not
 * replay their entry animation as toggling its class would.
 */
function collapsedHeight(feed: Element) {
  const probe = feed.cloneNode(true) as HTMLElement;
  probe.classList.add("collapsed");
  probe.removeAttribute("aria-label");
  probe.querySelectorAll("[id]").forEach((el) => el.removeAttribute("id"));
  probe.style.cssText = `position: absolute; left: 0; bottom: 0; width: ${feed.getBoundingClientRect().width}px; visibility: hidden`;
  feed.parentElement!.appendChild(probe);
  const h = probe.getBoundingClientRect().height;
  probe.remove();
  return h;
}
const stage = new Stage(sceneEl, {
  freeBand,
  topCard,
  ambientOcclusion,
  scenery: (scene) => theme.build(scene),
  background: theme.background,
  lighting: theme.lighting,
  bloom: theme.bloom,
});
const state = new ClusterState();
/** Simulated time for countdown rings and packet flights; everything else runs on wall time. */
const simClock = new SimClock();
const packets = new PacketSystem(stage.scene, theme.keepClear);
const sparkles = new Sparkles(stage.scene);
stage.scene.add(lampLight);
let beans: Mochi[] = [];
/** The role each member last showed, so the theme hears about changes once. */
let shownRoles: (Role | "Down" | null)[] = [];
/** Whether the cat model has loaded; until then events only update the state and the HUD. */
let castReady = false;
/** Shader warm-ups in flight. Frames are not drawn meanwhile, so no draw waits for a program link. */
let warming = 0;

/**
 * What the page shows of the protocol. Each quorum_started names the one that runs; until the
 * first, the static site goes by the parameter it passed on. A server ignores the parameter.
 */
let view = (wasmMode && ownView(params.get("protocol"))) || protocolView();
const hud = new Hud(document.getElementById("hud")!, source.labelKey, view, {
  restart: (n) => source.restart(n),
  killLeader: () => {
    const leader = state.leader;
    if (leader) source.kill(leader.id);
  },
  pause: () => source.pause(),
  resume: () => source.resume(),
  setTimeScale: (scale) => source.setTimeScale(scale),
  setAutoSlow: (enabled) => source.setAutoSlow(enabled),
  splitVote: () => source.splitVote(),
  toggleLang,
});
// The title card is built by the HUD above and changes height with its content; frame the scene again.
new ResizeObserver(() => stage.resize()).observe(document.querySelector(".title-card")!);

const from = new THREE.Vector3();
const to = new THREE.Vector3();

function rebuild(n: number) {
  for (const b of beans) {
    stage.scene.remove(b.root);
    b.dispose();
  }
  packets.clear();
  beginCast(shellCount(n, window.innerWidth, params.get("shells")));
  beans = Array.from({ length: n }, (_, id) => {
    const bean = new Mochi(id, view.memberTitleKey, theme.memberLook, view.reviveTitleKey);
    theme.dress?.(bean);
    const [x, z] = standAt(theme, id, n);
    bean.root.position.set(x, 0, z);
    stage.scene.add(bean.root);
    return bean;
  });
  shownRoles = beans.map(() => null);
  // Each member brings its own coat materials, whose programs are new to the renderer.
  warmShaders();
}

/**
 * Compiles the programs the scene needs, in parallel where KHR_parallel_shader_compile is
 * available. compileAsync also visits hidden objects, so the crowns, sleep lids and lamps of
 * the members are included; the sparkles are always in the scene, and the packets, which only
 * join the scene in flight, are added as samples while the compile is queued.
 */
function warmShaders() {
  const samples = packets.samples();
  stage.scene.add(samples);
  warming++;
  // A failed compile must not stop drawing; the programs then link on first use as before.
  void stage
    .compileAsync()
    .catch((err) => console.error(err))
    .finally(() => warming--);
  stage.scene.remove(samples);
}
warmShaders(); // The scenery, before the first frame

function onEvent(e: SimEvent) {
  // Integrate the time up to this event under the clock state that was in force, so the
  // event is stamped with the mirror's time at its receipt, also in a hidden tab.
  simClock.advance(performance.now());
  if (e.type === "clock") {
    simClock.apply(e);
    hud.setClock(e.paused, e.timeScale, e.factor, e.autoSlow);
    return;
  }
  if (state.apply(e, simClock.now)) {
    const next = protocolView(e.protocol);
    const changed = next.id !== view.id;
    if (changed) {
      view = next;
      hud.setView(view);
    }
    if (castReady) rebuild(state.size); // With the view above, which the labels take their title from
    hud.log(t("log.newRound", { n: e.members }), "good");
    if (changed && !ownView(view.id)) hud.log(t("log.noView", { protocol: view.name }));
    return;
  }
  if (!state.members[e.member]) return;
  // Undefined until the cast is built, which skips the packet and sparkle for the event.
  const bean = beans[e.member] as Mochi | undefined;

  switch (e.type) {
    case "message": {
      const target = beans[e.peer];
      // A hidden tab gets no animation frames, so packets spawned there would never
      // expire and would all appear at once when the tab is shown again.
      if (bean && target && e.message && !document.hidden) {
        packets.spawn(view.packetStyle(e.message, e.granted), e.durationMs, bean.anchor(from), target.anchor(to), simClock.now, () => target.receive());
      }
      break;
    }
    case "stopped":
      // The halted line already said so, if the view has one.
      if (state.members[e.member].halted && view.feed({ ...e, type: "halted" })) return;
      break;
  }
  const line = view.feed(e);
  if (line) hud.log(t(line.key, line.params), line.tone);
  if (e.type === "became_leader" && bean) sparkles.burst(bean.root.getWorldPosition(from));
}

// Clicking a bean stops it, or brings a stopped one back where the view allows it; a drag that
// rotates the camera does not count.
const raycaster = new THREE.Raycaster();
const pointer = new THREE.Vector2();
let downAt: { x: number; y: number } | null = null;
/** The bean under the mouse, whether or not a click on it does anything. */
let hovered: Mochi | null = null;

function pick(ev: PointerEvent): Mochi | null {
  const rect = stage.renderer.domElement.getBoundingClientRect();
  pointer.set(((ev.clientX - rect.left) / rect.width) * 2 - 1, -((ev.clientY - rect.top) / rect.height) * 2 + 1);
  raycaster.setFromCamera(pointer, stage.camera);
  const hit = raycaster.intersectObjects(beans.map((b) => b.hitMesh), false)[0];
  return hit ? (beans[hit.object.userData.memberId as number] ?? null) : null;
}

/** Whether a click on member m does anything. */
const clickable = (m: MemberState | undefined) => !!m && (m.alive || view.canRevive(state, m));

const canvas = stage.renderer.domElement;
canvas.addEventListener("pointerdown", (ev) => (downAt = { x: ev.clientX, y: ev.clientY }));
canvas.addEventListener("pointerup", (ev) => {
  if (!downAt || Math.hypot(ev.clientX - downAt.x, ev.clientY - downAt.y) > 6) return;
  const bean = pick(ev);
  const m = bean ? state.members[bean.id] : undefined;
  if (!m) return;
  if (m.alive) source.kill(m.id);
  else if (view.canRevive(state, m)) source.revive(m.id);
});
canvas.addEventListener("pointermove", (ev) => {
  if (ev.pointerType !== "mouse") return;
  const bean = pick(ev);
  if (bean !== hovered) {
    hovered?.setHover(false);
    bean?.setHover(true);
    hovered = bean;
  }
  updateCursor();
});
/** The frame loop calls it too: whether a click does anything can change while the mouse rests. */
function updateCursor() {
  const cursor = hovered && clickable(state.members[hovered.id]) ? "pointer" : "";
  if (canvas.style.cursor !== cursor) canvas.style.cursor = cursor;
}

const fpsTick = params.has("fps") ? createFpsMeter() : null;
const timer = new THREE.Timer();
timer.connect(document); // Pauses the clock while the tab is hidden
renderLoop();
function renderLoop(time?: number) {
  requestAnimationFrame(renderLoop);
  timer.update(time);
  fpsTick?.(time ?? performance.now());
  const dt = Math.min(timer.getDelta(), 0.1);
  const t = timer.getElapsed();
  simClock.advance(performance.now());
  stage.update();
  theme.animate?.(t, dt);
  beans.forEach((b, i) => {
    const m = state.members[i];
    if (!m) return;
    const role = m.alive ? m.role : "Down";
    const pose = view.pose(m.role);
    if (role !== shownRoles[i]) {
      shownRoles[i] = role;
      theme.onRole?.(b, m.alive ? pose : DOWN);
    }
    b.update(dt, t, m, pose, simClock.now, stage.camera.position, !state.leader, view.canRevive(state, m));
  });
  updateCursor();
  packets.update(simClock.now, stage.camera);
  sparkles.update(dt);
  hud.update(state);
  if (warming === 0) stage.render();
}

// The simulation starts while the cat model loads; members are built from the model, so
// the cast is built from the state once it has loaded.
source
  .connect(onEvent, (connected) => hud.setConnected(connected))
  .catch((err) => {
    console.error(err);
    hud.setConnected(false);
    hud.log(t("log.connectFailed", { error: String(err instanceof Error ? err.message : err) }), "bad");
  });
await loadCatModel();
castReady = true;
if (state.size > 0) rebuild(state.size);

function clampNumber(raw: string | null, min: number, max: number, fallback: number) {
  const n = Number(raw);
  return raw !== null && Number.isFinite(n) ? Math.min(max, Math.max(min, n)) : fallback;
}
