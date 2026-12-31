// The conversation with the manager of a project, kept on the server. This file
// follows it and sorts what belongs to an order into the order.
import { useEffect, useRef, useState } from "react";
import { readEvents } from "./api";

export interface Entry { id: number; at: number; kind: string; data: Record<string, unknown> & { role?: string; by?: string; brain?: string; order?: number; text?: string; error?: string; state?: string } }
export interface Question { entry: Entry; answer?: Entry }
export type Item =
  | { type: "entry"; entry: Entry }
  | { type: "ask"; ask: Question }
  | { type: "order"; order: Entry; steps: Entry[]; asks: Question[]; check?: Entry; result?: Entry };

/** Entries in the order of the page. Only what came after the last cut is current. */
export function itemsOf(entries: Entry[], all = false): Item[] {
  const items: Item[] = [];
  const orders = new Map<number, Extract<Item, { type: "order" }>>();
  const asks = new Map<string, Question>();
  const from = all ? 0 : entries.findLastIndex((e) => e.kind === "cut") + 1;
  for (const entry of entries.slice(from)) {
    const order = entry.data.order === undefined ? undefined : orders.get(entry.data.order);
    if (entry.kind === "order") {
      const made = { type: "order", order: entry, steps: [], asks: [] } as Extract<Item, { type: "order" }>;
      orders.set(entry.data.order!, made);
      items.push(made);
    } else if (entry.kind === "ask") {
      const ask: Question = { entry };
      asks.set(String(entry.data.ask), ask);
      if (order) order.asks.push(ask);
      else items.push({ type: "ask", ask });
    } else if (entry.kind === "answer") {
      const ask = asks.get(String(entry.data.ask));
      if (ask) ask.answer = entry;
    } else if (order) {
      if (entry.kind === "check") order.check = entry;
      else if (entry.kind === "result") order.result = entry;
      else order.steps.push(entry);
    } else items.push({ type: "entry", entry });
  }
  return items;
}

/** Follows a conversation. The server goes on when the page is closed, and tells
 * what was missed when it is opened again. */
export function useTalk(project: string, onWork: (runId: string) => void) {
  const [entries, setEntries] = useState<Entry[]>([]);
  const [run, setRun] = useState("");
  const [ready, setReady] = useState(false);
  const told = useRef(onWork);
  told.current = onWork;
  useEffect(() => {
    const control = new AbortController();
    let last = 0;
    let before: string | undefined;
    const listen = async () => {
      while (!control.signal.aborted) {
        try {
          const r = await fetch(`/api/v1/projects/${project}/talk?after=${last}`, { signal: control.signal });
          if (r.status === 404 || r.status === 403) return;
          if (r.ok) await readEvents(r, (type, d) => {
            if (type === "entry") {
              const e = d as unknown as Entry;
              if (e.id <= last) return;
              last = e.id;
              setEntries((old) => [...old, e]);
            } else if (type === "state") {
              const id = String(d.runId);
              setRun(id);
              setReady(true);
              if (before !== undefined && before !== id) told.current(id);
              before = id;
            }
          });
        } catch { /* asked again below */ }
        if (!control.signal.aborted) await new Promise((done) => setTimeout(done, 1500));
      }
    };
    void listen();
    return () => control.abort();
  }, [project]);
  return { entries, run, ready };
}
