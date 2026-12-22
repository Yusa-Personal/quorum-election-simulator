import { onLangChange, t, type MessageKey } from "../i18n/index";
import type { ClusterState, MemberState } from "../sim/state";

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

const ROLE_TEXT: Record<string, MessageKey> = {
  leader: "role.leader",
  candidate: "role.candidate",
  follower: "role.follower",
  down: "role.down",
};

/**
 * Formats a clock factor for display with at most two decimals and no trailing zeros,
 * so a fractional factor such as 1.1 * 3 shows 3.3 rather than 3.3000000000000003.
 */
export function formatFactor(factor: number): string {
  return String(Math.round(factor * 100) / 100);
}

/** The legend entries in the order they appear, each the text after its icon. */
const LEGEND_KEYS: MessageKey[] = [
  "hud.legend.leader",
  "hud.legend.candidate",
  "hud.legend.countdown",
  "hud.legend.down",
  "hud.legend.requestVote",
  "hud.legend.voteYes",
  "hud.legend.voteNo",
  "hud.legend.heartbeat",
];
const STAT_KEYS: MessageKey[] = ["hud.stat.term", "hud.stat.leader", "hud.stat.alive", "hud.stat.majority"];

function memberKind(m: MemberState): string {
  return m.alive ? m.role.toLowerCase() : "down";
}

/** The HTML overlay: cluster stats, member roster, controls, legend and an event feed. */
export class Hud {
  private readonly term: HTMLElement;
  private readonly leader: HTMLElement;
  private readonly alive: HTMLElement;
  private readonly majority: HTMLElement;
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

  /** @param sourceLabelKey The text key of the event source, which sim/ cannot resolve itself. */
  constructor(root: HTMLElement, sourceLabelKey: MessageKey, actions: HudActions) {
    root.innerHTML = `
      <section class="panel title-card">
        <header class="masthead">
          <h1>Quorum<span>Kitties</span></h1>
          <p class="subtitle">${t("hud.subtitle")}</p>
        </header><button type="button" class="chip-btn lang-toggle" data-action="lang" aria-label="${t("hud.lang.label")}" title="${t("hud.lang.label")}">${t("hud.lang")}</button>
        <div class="rule" aria-hidden="true"><i></i></div>
        <dl class="stats">
          <div><dt>${t("hud.stat.term")}</dt><dd data-k="term">0</dd></div>
          <div><dt>${t("hud.stat.leader")}</dt><dd data-k="leader">—</dd></div>
          <div><dt>${t("hud.stat.alive")}</dt><dd data-k="alive">0 / 0</dd></div>
          <div><dt>${t("hud.stat.majority")}</dt><dd data-k="majority">${t("hud.votes", { n: 0 })}</dd></div>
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
          <button type="button" class="btn" data-action="split-vote" title="${t("hud.splitVote.title")}">${t("hud.splitVote")}</button>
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
              <li><span class="ico ico-leader">${crown}</span>${t("hud.legend.leader")}</li>
              <li><span class="ico ico-candidate">${circle}</span>${t("hud.legend.candidate")}</li>
              <li><span class="ico ico-follower">${ring}</span>${t("hud.legend.countdown")}</li>
              <li><span class="ico ico-down">${hollow}</span>${t("hud.legend.down")}</li>
            </ul>
            <ul>
              <li><span class="ico ico-ask">${envelope}</span>${t("hud.legend.requestVote")}</li>
              <li><span class="ico ico-yes">${heart}</span>${t("hud.legend.voteYes")}</li>
              <li><span class="ico ico-no">${dot}</span>${t("hud.legend.voteNo")}</li>
              <li><span class="ico ico-beat">${pulse}</span>${t("hud.legend.heartbeat")}</li>
            </ul>
          </div>
          <p class="tip">${t("hud.tip")}</p>
        </section>
      </div>
    `;
    const q = (k: string) => root.querySelector<HTMLElement>(`[data-k="${k}"]`)!;
    this.term = q("term");
    this.leader = q("leader");
    this.alive = q("alive");
    this.majority = q("majority");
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
    this.bindTexts(root);
    onLangChange(() => this.applyLang());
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
    text(one(".subtitle"), "hud.subtitle");
    all(".stats dt").forEach((dt, i) => text(dt, STAT_KEYS[i]));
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
    text(this.splitVoteBtn, "hud.splitVote");
    attr(this.splitVoteBtn, "title", "hud.splitVote.title");
    attr(this.feedCard, "aria-label", "hud.feed.label");
    text(one(".feed h2"), "hud.feed.title");
    text(this.legendToggle, "hud.legend.toggle");
    attr(this.feedToggle, "aria-label", "hud.feed.toggle");
    attr(this.legend, "aria-label", "hud.legend.label");
    text(one(".legend h2"), "hud.legend.title");
    // The text node after each icon, so the icon stays.
    all(".legend-cols li").forEach((li, i) => text(li.lastChild!, LEGEND_KEYS[i]));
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
    this.splitVoteBtn.disabled = !state.canSplitVote;
    const leader = state.leader;
    const kinds = state.members.map(memberKind);
    const key = `${state.term}|${leader?.id}|${kinds.join(",")}`;
    if (key === this.lastKey) return;
    this.lastKey = key;

    this.term.textContent = String(state.term);
    if (leader) {
      this.leader.innerHTML = `<span class="crown">${crown}</span>${t("member.name", { id: leader.id })}`;
    } else {
      this.leader.textContent = state.aliveCount ? t("hud.leader.electing") : "—";
    }
    this.leader.classList.toggle("pending", !leader);
    this.alive.textContent = `${state.aliveCount} / ${state.size}`;
    this.majority.textContent = t("hud.votes", { n: state.majority });
    this.alive.classList.toggle("warn", state.aliveCount < state.majority);
    this.killLeaderBtn.disabled = !leader;
    this.sizeButtons.forEach((b) => b.classList.toggle("active", Number(b.dataset.n) === state.size));

    this.roster.innerHTML = kinds
      .map((kind, id) => {
        const role = t(ROLE_TEXT[kind]);
        return `<li class="${kind}" title="${t("member.name", { id })} · ${role}"><b>${id}</b><span>${role}</span></li>`;
      })
      .join("");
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
