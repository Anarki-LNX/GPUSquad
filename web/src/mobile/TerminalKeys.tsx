// The row of extra keys below a terminal. Pressing one keeps the keyboard open.
import type { Terminal } from "@xterm/xterm";
import type { ReactNode, RefObject } from "react";
import { attempt } from "../lib/api";
import { Icon } from "../lib/icons";
import { useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { arrow, held } from "./keys";

export function TerminalKeys({ of }: { of: RefObject<Terminal | undefined> }) {
  const t = useText();
  const { ctrl, alt } = useStore(held, (h) => h);
  const type = (data: string) => of.current?.input(data);
  const go = (letter: Parameters<typeof arrow>[0]) => type(arrow(letter, of.current?.modes.applicationCursorKeysMode ?? false));
  const key = (face: ReactNode, run: () => void, label?: string, pressed?: boolean) => (
    <button key={label ?? String(face)} aria-label={label} aria-pressed={pressed} onPointerDown={(e) => e.preventDefault()} onMouseDown={(e) => e.preventDefault()} onClick={run}>{face}</button>
  );
  return (
    <div className="keys-row" role="toolbar" aria-label={t("press.extra")}>
      {key("Esc", () => type("\x1b"))}{key("^C", () => type("\x03"))}{key("/", () => type("/"))}{key("|", () => type("|"))}{key("-", () => type("-"))}{key("↑", () => go("A"), t("press.up"))}
      {navigator.clipboard ? key(<Icon name="paste" />, () => void attempt(navigator.clipboard.readText().then((text) => of.current?.paste(text))), t("press.paste")) : key("_", () => type("_"))}
      {key("Tab", () => type("\t"))}{key(t("press.ctrl"), () => held.set({ ctrl: !ctrl }), undefined, ctrl)}{key("Alt", () => held.set({ alt: !alt }), undefined, alt)}{key("~", () => type("~"))}{key("←", () => go("D"), t("press.left"))}{key("↓", () => go("B"), t("press.down"))}{key("→", () => go("C"), t("press.right"))}
    </div>
  );
}
