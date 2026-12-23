import { en } from "./en";
import { zhHant } from "./zh-Hant";

export type MessageKey = keyof typeof zhHant;
export type MessageParams = Record<string, string | number>;
export type Lang = "zh-Hant" | "en";

export const LANGS: readonly Lang[] = ["zh-Hant", "en"];

const DICTIONARIES: Record<Lang, Record<MessageKey, string>> = { "zh-Hant": zhHant, en };

let current: Lang = "zh-Hant";
const listeners: ((lang: Lang) => void)[] = [];

function isLang(value: unknown): value is Lang {
  return typeof value === "string" && (LANGS as readonly string[]).includes(value);
}

/** The language t() reads. */
export function getLang(): Lang {
  return current;
}

/** Changes the language t() reads and tells each onLangChange listener, if it changed. */
export function setLang(lang: Lang) {
  if (lang === current) return;
  current = lang;
  for (const listener of listeners) listener(lang);
}

/** Calls `listener` after every change of language. */
export function onLangChange(listener: (lang: Lang) => void) {
  listeners.push(listener);
}

/**
 * The initial language, in this order: a valid `lang` query parameter, then a valid saved
 * choice, then the first preferred language (a tag starting with `zh` gives zh-Hant, Simplified
 * Chinese included; anything else gives en). Pure: the caller reads the URL, storage and browser.
 */
export function detectLang(search: string, saved: string | null | undefined, languages: readonly string[]): Lang {
  const query = new URLSearchParams(search).get("lang");
  if (isLang(query)) return query;
  if (isLang(saved)) return saved;
  const first = languages[0];
  return first !== undefined && first.toLowerCase().startsWith("zh") ? "zh-Hant" : "en";
}

/**
 * `search` with each `lang` parameter set to `lang` and every other parameter left exactly as
 * written (so `?fps` stays `?fps`). Returns `search` unchanged when it has no `lang` parameter.
 */
export function withLang(search: string, lang: Lang): string {
  const body = search.startsWith("?") ? search.slice(1) : search;
  if (body === "") return search;
  let found = false;
  const parts = body.split("&").map((part) => {
    const eq = part.indexOf("=");
    const name = eq === -1 ? part : part.slice(0, eq);
    let decoded: string;
    try {
      decoded = decodeURIComponent(name.replace(/\+/g, " "));
    } catch {
      return part;
    }
    if (decoded !== "lang") return part;
    found = true;
    return `${name}=${encodeURIComponent(lang)}`;
  });
  return found ? `?${parts.join("&")}` : search;
}

/**
 * The text for a key in the current language, with each `{name}` replaced by `params[name]`.
 * Values are inserted once and not scanned again, so a value that contains braces is shown as it is.
 */
export function t(key: MessageKey, params?: MessageParams): string {
  const text: string = DICTIONARIES[current][key];
  if (!params) return text;
  return text.replace(/\{(\w+)\}/g, (whole, name: string) => (Object.hasOwn(params, name) ? String(params[name]) : whole));
}
