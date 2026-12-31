// A terminal on the server. The session keeps running there when the browser is
// closed. Several people may watch, exactly one types and decides about the size.
import type { Terminal } from "@xterm/xterm";
import { useEffect, useRef, useState } from "react";
import { connect } from "../lib/server";
import { useText } from "../lib/settings";
import { useWide } from "../lib/wide";
import { typed } from "../mobile/keys";
import { TerminalKeys } from "../mobile/TerminalKeys";
import { createScreen, mountScreen } from "./screen";

interface Status { writer: boolean; viewers: number; cols: number; rows: number }

export function RealTerminal({ id, onTitle, onOver }: { id: string; onTitle: (title: string) => void; onOver: () => void }) {
  const t = useText();
  const wide = useWide();
  const box = useRef<HTMLDivElement>(null);
  const shown = useRef<Terminal>(undefined);
  const socket = useRef<WebSocket>(undefined);
  const [status, setStatus] = useState<Status>();
  const [state, setState] = useState<"connecting" | "open" | "lost" | "ended">("connecting");
  const [code, setCode] = useState<number>();

  useEffect(() => {
    const screen = createScreen();
    const { term } = screen;
    shown.current = term;
    let writer = false;
    let stopped = false;
    let wait = 500;
    let timer = 0;
    const tell = (message: object) => socket.current?.readyState === WebSocket.OPEN && socket.current.send(JSON.stringify(message));
    const tellSize = () => tell({ type: "resize", cols: term.cols, rows: term.rows });
    const encoder = new TextEncoder();
    // Only the writer fits the terminal to the window. Everybody else sees its size.
    const fit = () => { if (writer) screen.fit(); };
    const unmount = mountScreen({ ...screen, fit }, box.current!);
    term.onTitleChange(onTitle);
    term.onResize(() => { if (writer) tellSize(); });
    term.onData((d) => { if (writer && socket.current?.readyState === WebSocket.OPEN) socket.current.send(encoder.encode(typed(d))); });
    term.onBinary((d) => { if (writer && socket.current?.readyState === WebSocket.OPEN) socket.current.send(Uint8Array.from(d, (c) => c.charCodeAt(0))); });
    const open = () => {
      const ws = new WebSocket(`${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/api/v1/terminals/${id}/ws`);
      ws.binaryType = "arraybuffer";
      socket.current = ws;
      ws.onopen = () => { wait = 500; setState("open"); term.reset(); };
      ws.onmessage = (e: MessageEvent<ArrayBuffer | string>) => {
        if (typeof e.data !== "string") { term.write(new Uint8Array(e.data)); return; }
        const m = JSON.parse(e.data) as { type: string; code?: number } & Status;
        if (m.type === "status") {
          const took = m.writer && !writer;
          writer = m.writer;
          setStatus(m);
          if (!writer) term.resize(Math.max(m.cols, 2), Math.max(m.rows, 2));
          else if (took) { screen.fit(); tellSize(); term.focus(); }
        } else if (m.type === "exit") {
          stopped = true;
          setCode(m.code);
          setState("ended");
          if (m.code === 0) onOver(); // left on purpose; a failure stays readable
        }
      };
      ws.onclose = (e) => {
        writer = false;
        if (stopped) return;
        if (e.code === 1008) { stopped = true; setState("ended"); void connect(); return; } // logged out or right removed
        setState("lost");
        timer = window.setTimeout(open, wait);
        wait = Math.min(wait * 2, 10000);
      };
    };
    open();
    return () => { stopped = true; clearTimeout(timer); socket.current?.close(); unmount(); term.dispose(); };
  }, [id]); // eslint-disable-line

  const watching = state === "open" && status && (!status.writer || status.viewers > 1);
  return <>
    {(state === "lost" || state === "ended" || watching) && (
      <p className="term-note">
        {state === "lost" && t("terminal.lost")}
        {state === "ended" && (code === undefined ? t("terminal.over") : t("terminal.ended", { code }))}
        {watching && <>{t("terminal.viewers", { n: status.viewers })}{!status.writer && <button onClick={() => socket.current?.send(JSON.stringify({ type: "take" }))}>{t("terminal.take")}</button>}</>}
      </p>
    )}
    <div ref={box} className="terminal-box" />
    {!wide && status?.writer && <TerminalKeys of={shown} />}
  </>;
}
