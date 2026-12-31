// Personal settings of this browser: language, theme, navigation, motion.
import { useState } from "react";
import { createStore, useStore } from "./store";
import de from "../locales/de.json";
import en from "../locales/en.json";

export type Lang = "de" | "en";
export const pages = ["overview", "models", "chat", "voice", "pictures", "projects", "terminal", "sources", "logs", "settings"] as const;
/** Pages without a menu item of their own; they belong to the settings. */
const inner = ["modules"] as const;
export type MenuPage = (typeof pages)[number];
export type Page = MenuPage | (typeof inner)[number];
/** The menu item that is lit while a page is open. */
export const itemOf = (page: Page): MenuPage => (page === "modules" ? "settings" : page);
export type Motion = "full" | "calm" | "none";
export type LayoutName = "classic" | "squad" | "orbit";
interface Theme { layout?: LayoutName; name: Record<Lang, string>; scheme: string; vars: Record<string, string> }

const files = import.meta.glob<Theme>("../../../themes/*/theme.json", { eager: true, import: "default" });
/** All themes by folder name. */
export const themes: Record<string, Theme> = Object.fromEntries(Object.entries(files).map(([path, t]) => [path.split("/").at(-2), t]));

interface Settings { lang: Lang; theme: string; side: "left" | "right"; nav: "top" | "bottom"; motion: Motion }
const defaults: Settings = {
  lang: navigator.language.startsWith("de") ? "de" : "en", theme: "dark-glass", side: "left", nav: "top",
  motion: matchMedia("(prefers-reduced-motion: reduce)").matches ? "none" : "full",
};
function stored(): Partial<Settings> {
  try {
    return JSON.parse(localStorage.getItem("settings") ?? "{}") as Partial<Settings>;
  } catch {
    return {}; // unreadable settings: use the defaults
  }
}
export const settings = createStore<Settings>({ ...defaults, ...stored() });

/** Themes select a built-in layout. They never supply executable code. */
export function layoutOf(theme: Theme | undefined): LayoutName {
  return theme?.layout === "squad" || theme?.layout === "orbit" ? theme.layout : "classic";
}
export const useLayoutName = () => useStore(settings, (s) => layoutOf(themes[s.theme]));

/** The page named in the address, like #models. Anything else is the overview. */
export function pageOf(hash: string): Page {
  const name = hash.slice(1);
  return [...pages, ...inner].find((p) => p === name) ?? "overview";
}
export const view = createStore<{ page: Page; palette: boolean }>({ page: pageOf(globalThis.location?.hash ?? ""), palette: false });

/** Keeps the page in the address: reloading stays there, back and forward work. */
export function followAddress(): void {
  view.subscribe(() => {
    const { page } = view.get();
    if (page !== pageOf(location.hash)) history.pushState(null, "", `#${page}`);
  });
  addEventListener("popstate", () => view.set({ page: pageOf(location.hash) }));
}

/** Like useState for a text, but it survives reloading the page in this tab. */
export function useKept(key: string): [string, (value: string) => void] {
  const [value, set] = useState(() => sessionStorage.getItem(key) ?? "");
  return [value, (next) => { sessionStorage.setItem(key, next); set(next); }];
}

/** Forgets drafts and what was open: the next person at this browser is another one. */
export const forgetKept = () => sessionStorage.clear();

/** Writes the settings into the page and keeps them for the next visit. */
export function applySettings(): void {
  const s = settings.get();
  const theme = themes[s.theme] ?? themes["dark-glass"]!;
  const root = document.documentElement;
  for (const [k, v] of Object.entries(theme.vars)) root.style.setProperty(`--${k}`, v);
  root.style.colorScheme = theme.scheme;
  root.dataset.scheme = theme.scheme;
  root.dataset.layout = layoutOf(theme);
  root.dataset.side = s.side;
  root.lang = s.lang;
  root.dataset.motion = s.motion;
  localStorage.setItem("settings", JSON.stringify(s));
}

const texts: Record<Lang, Record<string, string>> = { de, en };

/** Translates a key. {name} parts are replaced by values. */
export function translate(lang: Lang, key: string, values: Record<string, string | number> = {}): string {
  const text = texts[lang][key] ?? key;
  return text.replace(/\{(\w+)\}/g, (_, k: string) => String(values[k] ?? ""));
}

/** Returns the translate function for the current language. */
export function useText() {
  const lang = useStore(settings, (s) => s.lang);
  return (key: string, values?: Record<string, string | number>) => translate(lang, key, values);
}

/** Formats a number, or says that it is not available. */
export function useNumber() {
  const lang = useStore(settings, (s) => s.lang);
  return (value: number | null | undefined, digits = 0) =>
    value == null ? translate(lang, "notAvailable") : value.toLocaleString(lang, { minimumFractionDigits: digits, maximumFractionDigits: digits });
}
