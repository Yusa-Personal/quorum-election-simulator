import { onLangChange, t, type MessageKey, type MessageParams } from "../i18n/index";
import { ClusterState } from "../sim/state";

export interface HudActions {
  restart(members?: number): void;
  killLeader(): void;
  pause(): void;
  resume(): void;
  setTimeScale(scale: number): void;
  setAutoSlow(enabled: boolean): void;
  splitVote(): void;
  /** The 中 / EN button: switch to the other language. */
  toggleLang(): void;
}

interface HudText {
  key: MessageKey;
  params?: MessageParams;
}

/** One stat cell; `id` is also its data-k name. */
interface HudStat {
  id: "term" | "leader" | "highest" | "alive" | "majority";
  labelKey: MessageKey;
  value: string | HudText;
  crown?: boolean;
  pending?: boolean;
  warn?: boolean;
}

interface HudLegendEntry {
  column: "members" | "messages";
  icon: keyof typeof LEGEND_ICONS;
  key: MessageKey;
}

/** What the HUD shows of a protocol, as keys that it resolves in the current language. */
export interface HudView {
  /** The protocol's name, shown as it is in every language. */
  name: string;
  subtitleKey: MessageKey;
  /** The label of the button that stops the leader. */
  stopLeaderKey: MessageKey;
  /** The tip under the legend. */
  tipKey: MessageKey;
  /** The stat cells for a state; their ids, order and labels never change. */
  stats(state: ClusterState): HudStat[];
  legend: readonly HudLegendEntry[];
  scenarios: {
    splitVote:
      | { offered: true; key: MessageKey; titleKey: MessageKey; canRun(state: ClusterState): boolean }
      | { offered: false };
  };
}

type Tone = "info" | "vote" | "good" | "bad";

const MEMBER_CHOICES = [3, 5, 7];
const SCALE_CHOICES = [1, 2, 3, 5, 10, 20];
const FEED_LIMIT = 6;

const svg = (body: string, attrs = "") => `<svg viewBox="0 0 24 24" aria-hidden="true" ${attrs}>${body}</svg>`;
const crown = svg(`<path d="M4 17.5h16l1.2-9-4.9 3.6L12 5.5l-4.3 6.6-4.9-3.6z"/><rect x="4" y="18.8" width="16" height="1.7" rx=".85"/>`);
const circle = svg(
  `<circle cx="12" cy="12" r="8.5" fill="none" stroke-width="1.4"/><circle cx="12" cy="12" r="5" fill="none" stroke-width="1" stroke-dasharray="2 2.2"/><path d="M12 8.6l1 2.4 2.4 1-2.4 1-1 2.4-1-2.4-2.4-1 2.4-1z" stroke="none"/>`,
);
const ring = svg(
  `<circle cx="12" cy="12" r="8" fill="none" stroke-width="3" class="track"/><circle cx="12" cy="12" r="8" fill="none" stroke-width="3" stroke-dasharray="34 60" stroke-linecap="round" transform="rotate(-90 12 12)"/>`,
);
const envelope = svg(
  `<rect x="3.5" y="6.5" width="17" height="11.5" rx="2.2" fill="none" stroke-width="1.5"/><path d="M4.5 8l7.5 5.4L19.5 8" fill="none" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/>`,
);
const heart = svg(
  `<path d="M12 19.5s-6.6-4-8.3-8C2.4 8.4 4.2 5.5 7.2 5.5c1.9 0 3.1 1 3.8 2.1h2c.7-1.1 1.9-2.1 3.8-2.1 3 0 4.8 2.9 3.5 6-1.7 4-8.3 8-8.3 8z"/>`,
);
// One soft shape without a base line, as the crown packet, so it differs from the leader's crown.
const smallCrown = svg(`<path d="M7 17h10l1.4-7-3.6 2.6L12 7.5l-2.8 5.1L5.6 10z" stroke-width="2" stroke-linejoin="round"/>`);
const dot = svg(`<circle cx="12" cy="12" r="5"/>`);
const hollow = svg(`<circle cx="12" cy="12" r="5" fill="none" stroke-width="1.6"/>`);
const pulse = svg(`<circle cx="12" cy="12" r="3.2"/><circle cx="12" cy="12" r="7.5" fill="none" stroke-width="1.3" opacity=".6"/>`);
const chevron = svg(`<path d="M6.5 9.5l5.5 5.5 5.5-5.5" fill="none" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>`);

const sliders = svg(
  `<path d="M4 7.5h7M17 7.5h3M4 16.5h3M13 16.5h7" stroke-width="1.8" stroke-linecap="round"/><circle cx="14" cy="7.5" r="2.6" fill="none" stroke-width="1.8"/><circle cx="10" cy="16.5" r="2.6" fill="none" stroke-width="1.8"/>`,
);

/** The class suffix and the drawing of each legend icon. */
const LEGEND_ICONS = {
  leader: ["leader", crown],
  candidate: ["candidate", circle],
  countdown: ["follower", ring],
  down: ["down", hollow],
  ask: ["ask", envelope],
  yes: ["yes", heart],
  no: ["no", dot],
  crown: ["crown", smallCrown],
  beat: ["beat", pulse],
} as const;

/**
 * Formats a clock factor for display with at most two decimals and no trailing zeros,
 * so a fractional factor such as 1.1 * 3 shows 3.3 rather than 3.3000000000000003.
 */
export function formatFactor(factor: number): string {
  return String(Math.round(factor * 100) / 100);
}

const showText = (text: string | HudText) => (typeof text === "string" ? text : t(text.key, text.params));

/** Where a text that only a change of language alters goes: the element, the attribute (null for its text) and the text. */
type BoundText = [Node, string | null, () => string];

function showBound(texts: readonly BoundText[]) {
  for (const [node, name, text] of texts) {
    if (name === null) node.textContent = text();
    else (node as Element).setAttribute(name, text());
  }
}

/** A panel that opens on demand over the scene, and the button that opens and closes it. */
interface Popover {
  panel: HTMLElement;
  toggle: HTMLButtonElement;
}

/** The HTML overlay: cluster stats, the main controls, an event feed, and settings and legend on demand. */
export class Hud {
  private view!: HudView; // Set by setView, which the constructor calls
  private readonly subtitle: HTMLElement;
  private readonly stats: HTMLElement;
  /** The value cells, in the order of the view's stats. */
  private statCells: HTMLElement[] = [];
  private readonly legendColumns: Record<HudLegendEntry["column"], HTMLElement>;
  /** The connection dots, on the settings button and on the status line. */
  private readonly connDots: readonly Element[];
  private readonly feedCard: HTMLElement;
  private readonly feed: HTMLElement;
  private readonly legend: Popover;
  private readonly settings: Popover;
  /** The effective clock factor on the settings button. */
  private readonly speed: HTMLElement;
  private readonly sizeButtons: HTMLButtonElement[] = [];
  private readonly killLeaderBtn: HTMLButtonElement;
  private readonly scaleButtons: HTMLButtonElement[] = [];
  private readonly pauseBtn: HTMLButtonElement;
  private readonly autoSlowBtn: HTMLButtonElement;
  private readonly splitVoteBtn: HTMLButtonElement;
  private readonly feedToggle: HTMLButtonElement;
  private readonly tip: HTMLElement;
  private readonly sourceText: HTMLElement;
  private readonly sourceLabelKey: MessageKey;
  /** Each static text of the HUD, and each that comes from the view. */
  private readonly texts: BoundText[] = [];
  private viewTexts: BoundText[] = [];
  private lastKey = "";
  /** The last clock event, the connection state and the cluster state, to show again in another language. */
  private clock: [paused: boolean, timeScale: number, factor: number, autoSlow: boolean] | null = null;
  private connected: boolean | null = null;
  private lastState: ClusterState | null = null;
  /** The paused state of the last clock event; the pause button acts on it. */
  private paused = false;
  /** The automatic slow motion switch of the last clock event; its button acts on it. */
  private autoSlow = true;

  /**
   * @param sourceLabelKey The text key of the event source, which sim/ cannot resolve itself.
   * @param view What the protocol shows; an entry file passes it, since ui/ does not import protocols/.
   */
  constructor(root: HTMLElement, sourceLabelKey: MessageKey, view: HudView, actions: HudActions) {
    root.innerHTML = `
      <div class="top">
      <section class="panel title-card">
        <header class="masthead">
          <h1>Quorum<span>Kitties</span></h1>
          <p class="subtitle"></p>
        </header><button type="button" class="chip-btn lang-toggle" data-action="lang" aria-label="${t("hud.lang.label")}" title="${t("hud.lang.label")}">${t("hud.lang")}</button>
        <div class="rule" aria-hidden="true"><i></i></div>
        <dl class="stats"></dl>
        <div class="controls actions">
          <button type="button" class="btn" data-action="pause" aria-pressed="false">${t("hud.pause")}</button>
          <button type="button" class="btn btn-primary" data-action="kill-leader"></button>
          <button type="button" class="btn" data-action="split-vote" title=""></button>
          <button type="button" class="btn settings-toggle" data-action="settings" aria-expanded="false" aria-controls="hud-settings"><i class="conn-dot"></i><span data-k="speed">—</span>${sliders}</button>
        </div>
      </section>
      <section class="panel popover settings" id="hud-settings">
        <h2>${t("hud.settings.title")}</h2>
        <div class="settings-row">
          <span class="ctl-label" aria-hidden="true">${t("hud.members.label")}</span>
          <div class="segmented" role="group" aria-label="${t("hud.members.group")}">
            ${MEMBER_CHOICES.map((n) => `<button type="button" data-n="${n}" aria-label="${t("hud.members.choice", { n })}">${n}</button>`).join("")}
          </div>
          <button type="button" class="btn" data-action="restart">${t("hud.restart")}</button>
        </div>
        <div class="settings-row">
          <span class="ctl-label" aria-hidden="true">${t("hud.speed.label")}</span>
          <div class="segmented" role="group" aria-label="${t("hud.speed.group")}">
            ${SCALE_CHOICES.map((n) => `<button type="button" data-scale="${n}">${n}×</button>`).join("")}
          </div>
        </div>
        <button type="button" class="settings-row switch" role="switch" data-action="auto-slow" aria-checked="true"><span>${t("hud.autoSlow")}</span><i aria-hidden="true"></i></button>
        <p class="conn"><i class="conn-dot"></i><span data-k="source"></span></p>
      </section>
      </div>
      <div class="dock">
        <section class="panel feed collapsed" data-k="feed-card" aria-label="${t("hud.feed.label")}">
          <header class="panel-head">
            <h2>${t("hud.feed.title")}</h2>
            <button type="button" class="chip-btn icon feed-toggle" data-action="feed" aria-expanded="false" aria-controls="hud-feed" aria-label="${t("hud.feed.toggle")}">${chevron}</button>
          </header>
          <ul class="feed-list" id="hud-feed" data-k="feed" aria-live="polite" data-empty="${t("hud.feed.empty")}"></ul>
        </section>
        <div class="legend-corner">
        <button type="button" class="corner-btn" data-action="legend" aria-expanded="false" aria-controls="hud-legend">${t("hud.legend.toggle")}</button>
        <section class="panel popover legend" id="hud-legend" data-k="legend" aria-label="${t("hud.legend.label")}">
          <h2>${t("hud.legend.title")}</h2>
          <div class="legend-cols">
            <ul></ul>
            <ul></ul>
          </div>
          <p class="tip"></p>
        </section>
        </div>
      </div>
    `;
    const q = (k: string) => root.querySelector<HTMLElement>(`[data-k="${k}"]`)!;
    this.subtitle = root.querySelector(".subtitle")!;
    this.stats = root.querySelector(".stats")!;
    const [members, messages] = root.querySelectorAll<HTMLElement>(".legend-cols ul");
    this.legendColumns = { members, messages };
    this.speed = q("speed");
    this.connDots = [...root.querySelectorAll(".conn-dot")];
    this.feedCard = q("feed-card");
    this.feed = q("feed");
    this.tip = root.querySelector(".tip")!;
    this.sourceText = q("source");
    this.sourceLabelKey = sourceLabelKey;

    root.querySelectorAll<HTMLButtonElement>("[data-n]").forEach((b) => {
      this.sizeButtons.push(b);
      b.addEventListener("click", () => actions.restart(Number(b.dataset.n)));
    });
    root.querySelector('[data-action="restart"]')!.addEventListener("click", () => actions.restart());
    this.killLeaderBtn = root.querySelector('[data-action="kill-leader"]')!;
    this.killLeaderBtn.addEventListener("click", () => actions.killLeader());

    // The clock controls change nothing here on click: the HUD follows clock events only,
    // so every viewer of a shared session shows the same state.
    root.querySelectorAll<HTMLButtonElement>("[data-scale]").forEach((b) => {
      this.scaleButtons.push(b);
      b.addEventListener("click", () => actions.setTimeScale(Number(b.dataset.scale)));
    });
    this.pauseBtn = root.querySelector('[data-action="pause"]')!;
    this.pauseBtn.addEventListener("click", () => (this.paused ? actions.resume() : actions.pause()));
    this.autoSlowBtn = root.querySelector('[data-action="auto-slow"]')!;
    this.autoSlowBtn.addEventListener("click", () => actions.setAutoSlow(!this.autoSlow));
    this.splitVoteBtn = root.querySelector('[data-action="split-vote"]')!;
    this.splitVoteBtn.addEventListener("click", () => actions.splitVote());

    // The feed starts collapsed to its latest line.
    this.feedToggle = root.querySelector('[data-action="feed"]')!;
    this.feedToggle.addEventListener("click", () => this.setFeedOpen(this.feedCard.classList.contains("collapsed")));
    this.settings = { panel: root.querySelector(".settings")!, toggle: root.querySelector('[data-action="settings"]')! };
    this.legend = { panel: q("legend"), toggle: root.querySelector('[data-action="legend"]')! };
    this.bindPopovers([this.settings, this.legend]);

    root.querySelector('[data-action="lang"]')!.addEventListener("click", () => actions.toggleLang());
    this.bindTexts(root);
    this.setView(view);
    onLangChange(() => this.applyLang());
  }

  /**
   * Shows another protocol. Only what depends on the view is written anew, so the clock state,
   * the feed, the open panels and the listeners of the controls stay as they are.
   */
  setView(view: HudView) {
    this.view = view;
    const state = this.lastState ?? new ClusterState(); // Before the first update
    const stats = view.stats(state);
    this.stats.innerHTML = `
          ${stats.map((s) => `<div><dt></dt><dd data-k="${s.id}"></dd></div>`).join("\n          ")}
        `;
    this.statCells = [...this.stats.querySelectorAll("dd")];
    this.showStats(stats);
    const labels = [...this.stats.querySelectorAll("dt")];
    this.viewTexts = [
      [this.subtitle, null, () => t(view.subtitleKey)],
      [this.killLeaderBtn, null, () => t(view.stopLeaderKey)],
      [this.tip, null, () => t(view.tipKey)],
      ...stats.map((s, i): BoundText => [labels[i], null, () => t(s.labelKey)]),
    ];

    for (const column of ["members", "messages"] as const) {
      const entries = view.legend.filter((entry) => entry.column === column);
      const ul = this.legendColumns[column];
      // The text node after each icon takes the text, so the icon stays.
      ul.innerHTML = `
              ${entries.map(({ icon }) => `<li><span class="ico ico-${LEGEND_ICONS[icon][0]}">${LEGEND_ICONS[icon][1]}</span> </li>`).join("\n              ")}
            `;
      [...ul.children].forEach((li, i) => this.viewTexts.push([li.lastChild!, null, () => t(entries[i].key)]));
    }

    const splitVote = view.scenarios.splitVote;
    if (splitVote.offered) {
      if (!this.splitVoteBtn.isConnected) this.settings.toggle.before(this.splitVoteBtn);
      this.viewTexts.push([this.splitVoteBtn, null, () => t(splitVote.key)], [this.splitVoteBtn, "title", () => t(splitVote.titleKey)]);
    } else {
      this.splitVoteBtn.remove();
    }

    showBound(this.viewTexts);
    this.showSource();
    this.lastKey = "";
    if (this.lastState) this.update(this.lastState);
  }

  /** Records where each static text of the template above goes, for applyLang. */
  private bindTexts(root: HTMLElement) {
    const one = (selector: string) => root.querySelector(selector)!;
    const all = (selector: string) => [...root.querySelectorAll(selector)];
    const text = (el: Node, key: MessageKey) => this.texts.push([el, null, () => t(key)]);
    const attr = (el: Node, name: string, key: MessageKey, params?: Record<string, number>) =>
      this.texts.push([el, name, () => t(key, params)]);

    const lang = one('[data-action="lang"]');
    text(lang, "hud.lang");
    attr(lang, "aria-label", "hud.lang.label");
    attr(lang, "title", "hud.lang.label");
    const [membersLabel, speedLabel] = all(".ctl-label");
    const [membersGroup, speedGroup] = all(".segmented");
    text(membersLabel, "hud.members.label");
    attr(membersGroup, "aria-label", "hud.members.group");
    for (const b of this.sizeButtons) attr(b, "aria-label", "hud.members.choice", { n: Number(b.dataset.n) });
    text(one('[data-action="restart"]'), "hud.restart");
    text(speedLabel, "hud.speed.label");
    attr(speedGroup, "aria-label", "hud.speed.group");
    text(this.autoSlowBtn.firstElementChild!, "hud.autoSlow");
    attr(this.settings.panel, "aria-label", "hud.settings.title");
    text(one(".settings h2"), "hud.settings.title");
    attr(this.feedCard, "aria-label", "hud.feed.label");
    text(one(".feed h2"), "hud.feed.title");
    attr(this.feed, "data-empty", "hud.feed.empty");
    attr(this.feedToggle, "aria-label", "hud.feed.toggle");
    text(this.legend.toggle, "hud.legend.toggle");
    attr(this.legend.panel, "aria-label", "hud.legend.label");
    text(one(".legend h2"), "hud.legend.title");
  }

  /** Shows every text in the current language, the dynamic cells from the last state. */
  private applyLang() {
    showBound(this.texts);
    showBound(this.viewTexts);
    if (this.clock) this.setClock(...this.clock);
    else this.showSource();
    this.lastKey = "";
    if (this.lastState) this.update(this.lastState);
  }

  private setFeedOpen(open: boolean) {
    this.feedCard.classList.toggle("collapsed", !open);
    this.feedToggle.setAttribute("aria-expanded", String(open));
  }

  /**
   * Makes each popover open and close with its button, and close on a press outside it or on
   * Escape. At most one is open, so they never cover each other on a small screen.
   */
  private bindPopovers(popovers: readonly Popover[]) {
    const isOpen = ({ panel }: Popover) => panel.classList.contains("open");
    const setOpen = ({ panel, toggle }: Popover, open: boolean) => {
      panel.classList.toggle("open", open);
      toggle.setAttribute("aria-expanded", String(open));
    };
    for (const p of popovers) {
      p.toggle.addEventListener("click", () => {
        const open = !isOpen(p);
        for (const other of popovers) setOpen(other, other === p && open);
      });
    }
    document.addEventListener("pointerdown", (ev) => {
      const target = ev.target as Node;
      // The button closes its own popover on click; closing it here too would open it again.
      for (const p of popovers) if (isOpen(p) && !p.panel.contains(target) && !p.toggle.contains(target)) setOpen(p, false);
    });
    document.addEventListener("keydown", (ev) => {
      if (ev.key !== "Escape") return;
      for (const p of popovers.filter(isOpen)) {
        // The focus must not stay on a control that is about to be hidden.
        if (p.panel.contains(document.activeElement)) p.toggle.focus();
        setOpen(p, false);
      }
    });
  }

  /** Shows the state of a clock event. The presets mark the chosen factor, not the effective one. */
  setClock(paused: boolean, timeScale: number, factor: number, autoSlow: boolean) {
    this.clock = [paused, timeScale, factor, autoSlow];
    this.paused = paused;
    this.autoSlow = autoSlow;
    this.pauseBtn.textContent = paused ? t("hud.resume") : t("hud.pause");
    this.pauseBtn.setAttribute("aria-pressed", String(paused));
    this.autoSlowBtn.setAttribute("aria-checked", String(autoSlow));
    this.scaleButtons.forEach((b) => b.classList.toggle("active", Number(b.dataset.scale) === timeScale));
    this.showSource();
  }

  /**
   * The settings button shows the effective factor, which an election may slow further than the
   * chosen one. The status line names the source, the protocol and, once known, the connection.
   */
  private showSource() {
    const conn = this.connected === null ? null : t(this.connected ? "hud.conn.online" : "hud.conn.offline");
    const speed = this.clock ? `${formatFactor(this.clock[2])}×` : "—";
    this.speed.textContent = speed;
    const label = [t("hud.settings.title"), speed, conn].filter(Boolean).join(" · ");
    this.settings.toggle.setAttribute("aria-label", label);
    this.settings.toggle.title = label;
    this.sourceText.textContent = [t(this.sourceLabelKey), this.view.name, conn].filter(Boolean).join(" · ");
  }

  setConnected(connected: boolean) {
    this.connected = connected;
    for (const dot of this.connDots) dot.classList.toggle("offline", !connected);
    this.showSource();
  }

  update(state: ClusterState) {
    this.lastState = state;
    // Before the early return: the key below does not cover failure counts.
    const splitVote = this.view.scenarios.splitVote;
    this.splitVoteBtn.disabled = !(splitVote.offered && splitVote.canRun(state));
    const leader = state.leader;
    const stats = this.view.stats(state);
    const key = `${JSON.stringify(stats)}|${leader?.id}|${state.size}`;
    if (key === this.lastKey) return;
    this.lastKey = key;

    this.showStats(stats);
    this.killLeaderBtn.disabled = !leader;
    this.sizeButtons.forEach((b) => b.classList.toggle("active", Number(b.dataset.n) === state.size));
  }

  private showStats(stats: HudStat[]) {
    stats.forEach(({ value, crown: crowned, pending, warn }, i) => {
      const cell = this.statCells[i];
      cell.textContent = showText(value);
      if (crowned) cell.insertAdjacentHTML("afterbegin", `<span class="crown">${crown}</span>`);
      cell.classList.toggle("pending", !!pending);
      cell.classList.toggle("warn", !!warn);
    });
  }

  /** Adds a line to the feed. The text is final: lines keep the language they were written in. */
  log(text: string, tone: Tone = "info") {
    const li = document.createElement("li");
    li.className = tone;
    li.textContent = text;
    this.feed.prepend(li);
    while (this.feed.children.length > FEED_LIMIT) this.feed.lastElementChild!.remove();
  }
}
