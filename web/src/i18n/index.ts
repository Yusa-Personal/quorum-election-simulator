import { zhHant } from "./zh-Hant";

export type MessageKey = keyof typeof zhHant;
export type MessageParams = Record<string, string | number>;

/**
 * The text for a key, with each `{name}` replaced by `params[name]`. Values are inserted once
 * and not scanned again, so a value that contains braces is shown as it is.
 */
export function t(key: MessageKey, params?: MessageParams): string {
  const text: string = zhHant[key];
  if (!params) return text;
  return text.replace(/\{(\w+)\}/g, (whole, name: string) => (Object.hasOwn(params, name) ? String(params[name]) : whole));
}
