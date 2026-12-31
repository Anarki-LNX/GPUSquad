// What practice and real terminals have in common: drawing, size and shortcuts.
import { FitAddon } from "@xterm/addon-fit";
import { WebglAddon } from "@xterm/addon-webgl";
import { Terminal } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import "@fontsource/jetbrains-mono/latin-400.css";
import { settings } from "../lib/settings";
import { isWide } from "../lib/wide";

/** Bright colours are the normal ones, a step closer to the text. */
const brighter = (color: string, text: string) => {
  const parts = (c: string) => [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16));
  const [a, b] = [parts(color), parts(text)];
  return `#${a.map((v, i) => Math.round(v + (b[i]! - v) * 0.35).toString(16).padStart(2, "0")).join("")}`;
};

function colors() {
  const css = getComputedStyle(document.documentElement);
  const c = (n: string) => css.getPropertyValue(`--${n}`).trim();
  const text = c("term-text");
  const names = ["red", "green", "yellow", "blue", "magenta", "cyan", "white"] as const;
  return {
    background: c("terminal"), foreground: text, cursor: c("term-cyan"), cursorAccent: c("terminal"), selectionBackground: `${c("term-blue")}66`, black: c("term-black"), brightBlack: c("term-dim"),
    ...Object.fromEntries(names.flatMap((n) => [[n, c(`term-${n}`)], [`bright${n[0]!.toUpperCase()}${n.slice(1)}`, brighter(c(`term-${n}`), text)]])),
  };
}

// The symbols of many prompts are only in a "Nerd Font" of the visitor, if there is one.
const fonts = "'JetBrains Mono', 'JetBrainsMono Nerd Font Mono', 'JetBrainsMono Nerd Font', 'FiraCode Nerd Font Mono', 'FiraCode Nerd Font', 'Symbols Nerd Font Mono', monospace";

export interface Screen { term: Terminal; element: HTMLDivElement; fit: () => void }

/** Creates a terminal that is not yet part of the page. */
export function createScreen(): Screen {
  const term = new Terminal({ fontFamily: fonts, fontSize: isWide() ? 14 : 12, lineHeight: 1.15, cursorBlink: false, scrollback: 10000, theme: colors() });
  const addon = new FitAddon();
  term.loadAddon(addon);
  const element = document.createElement("div");
  element.className = "xterm-host";
  term.open(element);
  term.attachCustomKeyEventHandler((e) => {
    if (e.type !== "keydown" || !e.ctrlKey) return true;
    const key = e.key.toLowerCase();
    if (key === "c" && term.hasSelection()) { void navigator.clipboard?.writeText(term.getSelection()); term.clearSelection(); return false; }
    return key !== "v"; // let the browser paste
  });
  settings.subscribe(() => { term.options.theme = colors(); });
  void document.fonts.load("14px 'JetBrains Mono'").then(() => { term.options.fontFamily = `${fonts} `; });
  return { term, element, fit: () => element.clientWidth > 40 && element.clientHeight > 20 && addon.fit() };
}

/** Puts a terminal into the page. Fast drawing is only used while it is visible,
 *  because browsers allow just a few such surfaces. Returns how to remove it. */
export function mountScreen({ term, element, fit }: Screen, box: HTMLElement): () => void {
  box.append(element);
  let webgl: WebglAddon | undefined;
  const drop = () => { webgl?.dispose(); webgl = undefined; };
  const seen = new IntersectionObserver(([e]) => {
    if (!e!.isIntersecting) { drop(); return; }
    if (webgl) return;
    try {
      webgl = new WebglAddon();
      webgl.onContextLoss(drop);
      term.loadAddon(webgl);
    } catch {
      webgl = undefined; // normal drawing keeps working
    }
  });
  seen.observe(element);
  const resize = new ResizeObserver(fit);
  resize.observe(element);
  return () => { seen.disconnect(); resize.disconnect(); drop(); element.remove(); };
}
