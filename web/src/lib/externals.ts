// What runs elsewhere, asked regularly while somebody looks at it.
import { useEffect } from "react";
import { api } from "./api";
import { createStore, useStore } from "./store";

interface Sum { requests: number; input: number; output: number }
export interface External {
  id: string; kind: string; name: string; model: string; host: string;
  running: number; tokensPerSecond: number | null; lastPerSecond?: number; waitMs: number; at: number; error: string; left: number; limit: number;
  today: Sum; month: Sum;
}
const externals = createStore<{ list: External[] }>({ list: [] });

/** All external accesses of this person, renewed faster while one is working. */
export function useExternals(): External[] {
  useEffect(() => {
    let timer = 0;
    let gone = false;
    const ask = async () => {
      if (!document.hidden) {
        const list = await api<External[]>("GET", "externals").catch(() => null);
        if (gone) return;
        if (list && JSON.stringify(list) !== JSON.stringify(externals.get().list)) externals.set({ list });
      }
      timer = window.setTimeout(() => void ask(), externals.get().list.some((x) => x.running) ? 1000 : 2500);
    };
    void ask();
    return () => { gone = true; clearTimeout(timer); };
  }, []);
  return useStore(externals, (s) => s.list);
}
