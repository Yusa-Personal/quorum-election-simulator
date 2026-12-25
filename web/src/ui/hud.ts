import { onLangChange, t, type MessageKey, type MessageParams } from "../i18n/index";
import { ClusterState, type MemberState } from "../sim/state";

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
  id: "term" | "leader" | "alive" | "majority";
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
  subtitleKey: MessageKey;
  /** The stat cells for a state; their ids, order and labels never change. */
  stats(state: ClusterState): HudStat[];
  legend: readonly HudLegendEntry[];
  scenarios: {
    splitVote: { offered: boolean; key: MessageKey; titleKey: MessageKey; canRun(state: ClusterState): boolean };
  };
}

type Tone = "info" | "vote" | "good" | "bad";

const MEMBER_CHOICES = [3, 5, 7];
const SCALE_CHOICES = [1, 2, 3, 5, 10, 20];
const FEED_LIMIT = 6;
const PHONE = "(max-width: 640px)";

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
const dot = svg(`<circle cx="12" cy="12" r="5"/>`);
const hollow = svg(`<circle cx="12" cy="12" r="5" fill="none" stroke-width="1.6"/>`);
const pulse = svg(`<circle cx="12" cy="12" r="3.2"/><circle cx="12" cy="12" r="7.5" fill="none" stroke-width="1.3" opacity=".6"/>`);
const chevron = svg(`<path d="M6.5 9.5l5.5 5.5 5.5-5.5" fill="none" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>`);

/** The class suffix and the drawing of each legend icon. */
const LEGEND_ICONS = {
  leader: ["leader", crown],
  candidate: ["candidate", circle],
  countdown: ["follower", ring],
  down: ["down", hollow],
  ask: ["ask", envelope],
  yes: ["yes", heart],
  no: ["no", dot],
  beat: ["beat", pulse],
} as const;

const ROLE_TEXT: Record<string, MessageKey> = {
  leader: "raft.role.leader",
  candidate: "raft.role.candidate",
  follower: "raft.role.follower",
  down: "role.down",
};

/**
 * Formats a clock factor for display with at most two decimals and no trailing zeros,
 * so a fractional factor such as 1.1 * 3 shows 3.3 rather than 3.3000000000000003.
 */
export function formatFactor(factor: number): string {
  return String(Math.round(factor * 100) / 100);
}

const showText = (text: string | HudText) => (typeof text === "string" ? text : t(text.key, text.params));

function memberKind(m: MemberState): string {
  return m.alive ? m.role.toLowerCase() : "down";
}

/** The HTML overlay: cluster stats, member roster, controls, legend and an event feed. */
export class Hud {
  private readonly view: HudView;
  /** The value cells, in the order of the view's stats. */
  private readonly statCells: HTMLElement[];
  private readonly conn: HTMLElement;
  private readonly roster: HTMLElement;
  private readonly feedCard: HTMLElement;
  private readonly feed: HTMLElement;
  private readonly legend: HTMLElement;
  private readonly sizeButtons: HTMLButtonElement[] = [];
  private readonly killLeaderBtn: HTMLButtonElement;
  private readonly scaleButtons: HTMLButtonElement[] = [];
  private readonly pauseBtn: HTMLButtonElement;
  private readonly autoSlowBtn: HTMLButtonElement;
  private readonly splitVoteBtn: HTMLButtonElement;
  private readonly feedToggle: HTMLButtonElement;
  private readonly legendToggle: HTMLButtonElement;
  private readonly sourceText: HTMLElement;
  private readonly sourceLabelKey: MessageKey;
  /** Each static text of the HUD: the element, the attribute (null for its text) and the text. */
  private readonly texts: [Node, string | null, () => string][] = [];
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
    this.view = view;
    const stats = view.stats(new ClusterState()); // Before the first update
    const splitVote = view.scenarios.splitVote;
    const legendColumn = (column: HudLegendEntry["column"]) =>
      view.legend
        .filter((entry) => entry.column === column)
        .map(({ icon, key }) => `<li><span class="ico ico-${LEGEND_ICONS[icon][0]}">${LEGEND_ICONS[icon][1]}</span>${t(key)}</li>`)
        .join("\n              ");
    root.innerHTML = `
      <section class="panel title-card">
        <header class="masthead">
          <h1>Quorum<span>Kitties</span></h1>
          <p class="subtitle">${t(view.subtitleKey)}</p>
        </header><button type="button" class="chip-btn lang-toggle" data-action="lang" aria-label="${t("hud.lang.label")}" title="${t("hud.lang.label")}">${t("hud.lang")}</button>
        <div class="rule" aria-hidden="true"><i></i></div>
        <dl class="stats">
          ${stats.map((s) => `<div><dt>${t(s.labelKey)}</dt><dd data-k="${s.id}"></dd></div>`).join("\n          ")}
        </dl>
        <ul class="roster" data-k="roster" aria-label="${t("hud.roster.label")}"></ul>
        <div class="controls">
          <span class="ctl-label" aria-hidden="true">${t("hud.members.label")}</span>
          <div class="segmented" role="group" aria-label="${t("hud.members.group")}">
            ${MEMBER_CHOICES.map((n) => `<button type="button" data-n="${n}" aria-label="${t("hud.members.choice", { n })}">${n}</button>`).join("")}
          </div>
          <span class="spacer"></span>
          <button type="button" class="btn" data-action="restart">${t("hud.restart")}</button>
          <button type="button" class="btn btn-primary" data-action="kill-leader">${t("hud.killLeader")}</button>
        </div>
        <div class="controls">
          <span class="ctl-label" aria-hidden="true">${t("hud.speed.label")}</span>
          <div class="segmented" role="group" aria-label="${t("hud.speed.group")}">
            ${SCALE_CHOICES.map((n) => `<button type="button" data-scale="${n}">${n}×</button>`).join("")}
          </div>
          <span class="spacer"></span>
          <button type="button" class="btn" data-action="pause" aria-pressed="false">${t("hud.pause")}</button>
        </div>
        <div class="controls">
          <button type="button" class="btn" data-action="auto-slow" aria-pressed="true">${t("hud.autoSlow")}</button>
          <span class="spacer"></span>
          <button type="button" class="btn" data-action="split-vote" title="${t(splitVote.titleKey)}">${t(splitVote.key)}</button>
        </div>
        <p class="conn" data-k="conn"><i></i><span data-k="source"></span></p>
      </section>
      <div class="dock">
        <section class="panel feed" data-k="feed-card" aria-label="${t("hud.feed.label")}">
          <header class="panel-head">
            <h2>${t("hud.feed.title")}</h2>
            <button type="button" class="chip-btn legend-toggle" data-action="legend" aria-expanded="false" aria-controls="hud-legend">${t("hud.legend.toggle")}</button>
            <button type="button" class="chip-btn icon feed-toggle" data-action="feed" aria-expanded="true" aria-controls="hud-feed" aria-label="${t("hud.feed.toggle")}">${chevron}</button>
          </header>
          <ul class="feed-list" id="hud-feed" data-k="feed" aria-live="polite"></ul>
        </section>
        <section class="panel legend" id="hud-legend" data-k="legend" aria-label="${t("hud.legend.label")}">
          <h2>${t("hud.legend.title")}</h2>
          <div class="legend-cols">
            <ul>
              ${legendColumn("members")}
            </ul>
            <ul>
              ${legendColumn("messages")}
            </ul>
          </div>
          <p class="tip">${t("hud.tip")}</p>
        </section>
      </div>
    `;
    const q = (k: string) => root.querySelector<HTMLElement>(`[data-k="${k}"]`)!;
    this.statCells = stats.map((s) => q(s.id));
    this.showStats(stats);
    this.conn = q("conn");
    this.roster = q("roster");
    this.feedCard = q("feed-card");
    this.feed = q("feed");
    this.legend = q("legend");
    this.sourceText = q("source");
    this.sourceLabelKey = sourceLabelKey;
    this.sourceText.textContent = t(sourceLabelKey); // Until the first clock event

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

    // The feed starts collapsed to its latest line on phones; the legend is a pop-up there.
    this.feedToggle = root.querySelector('[data-action="feed"]')!;
    this.legendToggle = root.querySelector('[data-action="legend"]')!;
    this.setFeedOpen(!window.matchMedia(PHONE).matches);
    this.feedToggle.addEventListener("click", () => this.setFeedOpen(this.feedCard.classList.contains("collapsed")));
    this.legendToggle.addEventListener("click", () => this.setLegendOpen(!this.legend.classList.contains("open")));

    root.querySelector('[data-action="lang"]')!.addEventListener("click", () => actions.toggleLang());
    this.bindTexts(root, stats);
    onLangChange(() => this.applyLang());
  }

  /** Records where each static text of the template above goes, for applyLang. */
  private bindTexts(root: HTMLElement, stats: HudStat[]) {
    const one = (selector: string) => root.querySelector(selector)!;
    const all = (selector: string) => [...root.querySelectorAll(selector)];
    const text = (el: Node, key: MessageKey) => this.texts.push([el, null, () => t(key)]);
    const attr = (el: Node, name: string, key: MessageKey, params?: Record<string, number>) =>
      this.texts.push([el, name, () => t(key, params)]);

    const lang = one('[data-action="lang"]');
    text(lang, "hud.lang");
    attr(lang, "aria-label", "hud.lang.label");
    attr(lang, "title", "hud.lang.label");
    text(one(".subtitle"), this.view.subtitleKey);
    all(".stats dt").forEach((dt, i) => text(dt, stats[i].labelKey));
    attr(this.roster, "aria-label", "hud.roster.label");
    const [membersLabel, speedLabel] = all(".ctl-label");
    const [membersGroup, speedGroup] = all(".segmented");
    text(membersLabel, "hud.members.label");
    attr(membersGroup, "aria-label", "hud.members.group");
    for (const b of this.sizeButtons) attr(b, "aria-label", "hud.members.choice", { n: Number(b.dataset.n) });
    text(one('[data-action="restart"]'), "hud.restart");
    text(this.killLeaderBtn, "hud.killLeader");
    text(speedLabel, "hud.speed.label");
    attr(speedGroup, "aria-label", "hud.speed.group");
    text(this.autoSlowBtn, "hud.autoSlow");
    text(this.splitVoteBtn, this.view.scenarios.splitVote.key);
    attr(this.splitVoteBtn, "title", this.view.scenarios.splitVote.titleKey);
    attr(this.feedCard, "aria-label", "hud.feed.label");
    text(one(".feed h2"), "hud.feed.title");
    text(this.legendToggle, "hud.legend.toggle");
    attr(this.feedToggle, "aria-label", "hud.feed.toggle");
    attr(this.legend, "aria-label", "hud.legend.label");
    text(one(".legend h2"), "hud.legend.title");
    // The text node after each icon, so the icon stays. The lines are in column order.
    const legend = (["members", "messages"] as const).flatMap((column) => this.view.legend.filter((entry) => entry.column === column));
    all(".legend-cols li").forEach((li, i) => text(li.lastChild!, legend[i].key));
    text(one(".tip"), "hud.tip");
  }

  /** Shows every text in the current language, the dynamic cells from the last state. */
  private applyLang() {
    for (const [node, name, text] of this.texts) {
      if (name === null) node.textContent = text();
      else (node as Element).setAttribute(name, text());
    }
    if (this.clock) this.setClock(...this.clock);
    else this.sourceText.textContent = t(this.sourceLabelKey);
    if (this.connected !== null) this.setConnected(this.connected);
    this.lastKey = "";
    if (this.lastState) this.update(this.lastState);
  }

  private setFeedOpen(open: boolean) {
    this.feedCard.classList.toggle("collapsed", !open);
    this.feedToggle.setAttribute("aria-expanded", String(open));
  }

  private setLegendOpen(open: boolean) {
    this.legend.classList.toggle("open", open);
    this.legendToggle.setAttribute("aria-expanded", String(open));
  }

  /** Shows the state of a clock event. The presets mark the chosen factor, not the effective one. */
  setClock(paused: boolean, timeScale: number, factor: number, autoSlow: boolean) {
    this.clock = [paused, timeScale, factor, autoSlow];
    this.paused = paused;
    this.autoSlow = autoSlow;
    this.pauseBtn.textContent = paused ? t("hud.resume") : t("hud.pause");
    this.pauseBtn.setAttribute("aria-pressed", String(paused));
    this.autoSlowBtn.setAttribute("aria-pressed", String(autoSlow));
    this.scaleButtons.forEach((b) => b.classList.toggle("active", Number(b.dataset.scale) === timeScale));
    const election = factor !== timeScale ? t("hud.status.election", { x: formatFactor(factor) }) : "";
    const pausedText = paused ? ` · ${t("hud.status.paused")}` : "";
    this.sourceText.textContent = `${t(this.sourceLabelKey)}${pausedText} · ${t("hud.status.speed", { x: formatFactor(timeScale) })}${election}`;
  }

  setConnected(connected: boolean) {
    this.connected = connected;
    this.conn.classList.toggle("offline", !connected);
    this.conn.title = connected ? t("hud.conn.online") : t("hud.conn.offline");
  }

  update(state: ClusterState) {
    this.lastState = state;
    // Before the early return: the key below does not cover failure counts.
    const splitVote = this.view.scenarios.splitVote;
    this.splitVoteBtn.disabled = !(splitVote.offered && splitVote.canRun(state));
    const leader = state.leader;
    const kinds = state.members.map(memberKind);
    const stats = this.view.stats(state);
    const key = `${JSON.stringify(stats)}|${leader?.id}|${kinds.join(",")}`;
    if (key === this.lastKey) return;
    this.lastKey = key;

    this.showStats(stats);
    this.killLeaderBtn.disabled = !leader;
    this.sizeButtons.forEach((b) => b.classList.toggle("active", Number(b.dataset.n) === state.size));

    this.roster.innerHTML = kinds
      .map((kind, id) => {
        const role = t(ROLE_TEXT[kind]);
        return `<li class="${kind}" title="${t("member.name", { id })} · ${role}"><b>${id}</b><span>${role}</span></li>`;
      })
      .join("");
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
