// A practice terminal, shown as long as the server offers no real ones.
// It is not connected to any computer.
import type { Terminal } from "@xterm/xterm";
import { useEffect, useRef } from "react";
import { settings, translate } from "../lib/settings";
import { createScreen, mountScreen, type Screen } from "./screen";

// Sessions outlive their panel, so that closing or moving a panel loses nothing.
const sessions = new Map<string, Screen>();
const say = (key: string, values?: Record<string, string>) => translate(settings.get().lang, key, values);

function run(term: Terminal, line: string): void {
  const [cmd = "", ...rest] = line.trim().split(/\s+/);
  switch (cmd) {
    case "": break;
    case "hilfe": case "help": term.writeln(say("terminal.help")); break;
    case "leeren": case "clear": term.clear(); break;
    case "echo": term.writeln(rest.join(" ")); break;
    case "farben": case "colors": term.writeln([31, 32, 33, 34, 35, 36].map((c) => `\x1b[${c}m██ ${c}\x1b[0m`).join("  ")); break;
    case "viel": case "lots": {
      const start = performance.now();
      for (let i = 1; i <= 5000; i++) term.write(`${i}  \x1b[3${1 + (i % 6)}m${"▪".repeat(i % 60)}\x1b[0m\r\n`);
      term.write("", () => { term.writeln(`${Math.round(performance.now() - start)} ms`); term.write("❯ "); });
      return;
    }
    default: term.writeln(say("terminal.unknown", { cmd }));
  }
  term.write("❯ ");
}

function create(id: string): Screen {
  const screen = createScreen();
  const { term } = screen;
  let line = "";
  term.onData((data) => {
    for (const ch of data) {
      if (ch === "\r") { term.write("\r\n"); const l = line; line = ""; run(term, l); }
      else if (ch === "\x7f") { if (line) { line = line.slice(0, -1); term.write("\b \b"); } }
      else if (ch === "\x03") { line = ""; term.write("^C\r\n❯ "); }
      else if (ch >= " ") { line += ch; term.write(ch); }
    }
  });
  term.writeln(say("terminal.banner"));
  term.write("❯ ");
  sessions.set(id, screen);
  return screen;
}

export function PracticeTerminal({ id }: { id: string }) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => mountScreen(sessions.get(id) ?? create(id), box.current!), [id]);
  return <div ref={box} className="terminal-box" />;
}
