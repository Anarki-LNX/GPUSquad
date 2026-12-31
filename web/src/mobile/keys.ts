// Keys that the keyboard of a phone does not have. Ctrl and Alt are held until
// the next letter.
import { createStore } from "../lib/store";

export const held = createStore<{ ctrl: boolean; alt: boolean }>({ ctrl: false, alt: false });

/** A letter with the held keys, as a terminal expects it. */
export function withHeld(data: string, { ctrl, alt }: { ctrl: boolean; alt: boolean }): string {
  if (data.length !== 1) return data; // arrows and pasted text stay as they are
  const code = data.toUpperCase().charCodeAt(0);
  const typed = ctrl && code >= 64 && code < 96 ? String.fromCharCode(code & 31) : ctrl && data === " " ? "\0" : data;
  return alt ? `\x1b${typed}` : typed;
}

/** Takes what was typed and lets go of the held keys. */
export function typed(data: string): string {
  const now = held.get();
  if (!now.ctrl && !now.alt) return data;
  held.set({ ctrl: false, alt: false });
  return withHeld(data, now);
}

/** An arrow. Programs that fill the screen ask for another form. */
export const arrow = (letter: "A" | "B" | "C" | "D", program: boolean) => `\x1b${program ? "O" : "["}${letter}`;
