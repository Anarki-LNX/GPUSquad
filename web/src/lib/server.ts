// Live state of the machine: one event stream in, short requests out.
import { forgetKept, pages } from "./settings";
import { api, attempt, onUnauthorized } from "./api";
import { createStore, useStore } from "./store";
import { join, type Fleet } from "./fleet";
import type { Info, Plan, ServerState } from "./types";

/** One point of the history: time, total power, highest temperature, mean load. */
export type Sample = [number, number | null, number | null, number | null];
const MAX_SAMPLES = 600;
/** Tokens per second of every loaded model at one moment. An idle model makes 0. */
export interface Rate { time: number; models: Record<string, number> }

export const server = createStore<{ info: Info | null; state: Fleet | null; online: boolean; samples: Sample[]; rates: Rate[] }>({
  info: null, state: null, online: false, samples: [], rates: [],
});

const known = (values: (number | null)[]) => values.filter((v): v is number => v !== null);
const sum = (v: number[]) => v.reduce((a, b) => a + b, 0);

/** Condenses the cards into one history point. Unknown values stay null. */
export function sampleOf(state: ServerState, time: number): Sample {
  const power = known(state.machine.cards.map((c) => c.powerW));
  const temp = known(state.machine.cards.map((c) => c.tempC));
  const load = known(state.machine.cards.map((c) => c.loadPct));
  return [time, power.length ? sum(power) : null, temp.length ? Math.max(...temp) : null, load.length ? sum(load) / load.length : null];
}

/** True when the server delivers another version of the page than the one that runs here. */
export const isOutdated = (mine: string | null | undefined, page: string) => !!mine && page.includes("/assets/index-") && !page.includes(mine);

/** After an update of the server the open page is an old one. It loads itself
 * again, but never while somebody is writing. */
async function renew(): Promise<void> {
  const page = await fetch("/", { cache: "no-store" }).then((r) => (r.ok ? r.text() : ""), () => "");
  if (!isOutdated(document.querySelector('script[src*="/assets/index-"]')?.getAttribute("src"), page)) return;
  const writing = [...document.querySelectorAll<HTMLInputElement>("textarea, input:not([type=checkbox], [type=radio])")].some((e) => e.value !== "");
  if (writing) setTimeout(() => void renew(), 10_000);
  else location.reload();
}

/** The menu without the pages of modules that are switched off. */
export function usePages() {
  const hidden = useStore(server, (s) => s.info?.hidden);
  return pages.filter((p) => !hidden?.includes(p));
}

let stream: EventSource | undefined;

/** Asks who is logged in and opens the event stream if that is allowed. */
export async function connect(): Promise<void> {
  const info = await attempt(api<Info>("GET", "info"));
  if (!info) { setTimeout(() => void connect(), 2000); return; }
  document.title = info.name;
  server.set({ info });
  stream?.close();
  stream = undefined;
  if (info.user === null) forgetKept();
  if (info.setupNeeded || info.user === null) { server.set({ state: null, samples: [], rates: [] }); return; }
  stream = new EventSource("/api/v1/events");
  stream.addEventListener("state", (e) => {
    const own = JSON.parse((e as MessageEvent<string>).data) as ServerState;
    const old = server.get();
    const state = join(own);
    const now = Date.now() / 1000;
    let { samples, rates } = old.state?.scenario !== state.scenario ? { samples: [], rates: [] } : old;
    if (now - (samples.at(-1)?.[0] ?? 0) >= 0.9) {
      samples = [...samples.slice(-MAX_SAMPLES + 1), sampleOf(state, now)];
      rates = [...rates.slice(-MAX_SAMPLES + 1), { time: now, models: Object.fromEntries(state.loaded.map((l) => [l.modelId, l.tokensPerSecond ?? 0])) }];
    }
    server.set({ state, samples, rates, online: true });
  });
  // Somebody has switched a module on or off, here or in another browser.
  stream.addEventListener("modules", (e) => {
    const { info } = server.get();
    if (info) server.set({ info: { ...info, hidden: JSON.parse((e as MessageEvent<string>).data) as string[] } });
  });
  let lost = !server.get().online;
  stream.onopen = () => { if (lost) void renew(); lost = false; };
  stream.onerror = () => {
    lost = true;
    server.set({ online: false });
    // A closed stream is not retried by the browser, for example after a logout elsewhere.
    if (stream?.readyState === EventSource.CLOSED) setTimeout(() => void connect(), 2000);
  };
}
onUnauthorized.run = () => { if (server.get().info?.user) void connect(); };

export const setScenario = (id: string) => attempt(api("POST", `scenario/${id}`));
export const unload = (id: string) => attempt(api("POST", `models/${encodeURIComponent(id)}/unload`));
export const ask = (id: string) => attempt(api("POST", `models/${encodeURIComponent(id)}/ask`));
export const cancelJob = (id: number | string) => attempt(api("DELETE", `jobs/${encodeURIComponent(String(id))}`));

/** Finds the plan the server computed for a model and a start card ("" = automatic). */
export const planFor = (state: ServerState, modelId: string, startCard: string): Plan | undefined =>
  state.plans.find((p) => p.modelId === modelId && p.startCard === startCard);

/** Name of a model, or its id when it is unknown. */
export const nameOf = (state: ServerState, id: string) => state.models.find((m) => m.id === id)?.name ?? id;

/** A load that would displace running models waits here for the user's decision. */
export const pending = createStore<{ plan: Plan | null }>({ plan: null });

/** Loads a model, or asks first when others would have to go. */
export function requestLoad(modelId: string, startCard: string): void {
  const state = server.get().state;
  const plan = state && planFor(state, modelId, startCard);
  if (!plan) return;
  if (plan.displaces.length && plan.verdict !== "no") pending.set({ plan });
  else void confirmLoad(plan, false);
}

/** Sends the load request. */
export const confirmLoad = (plan: Plan, confirm: boolean) =>
  attempt(api("POST", `models/${encodeURIComponent(plan.modelId)}/load`, { startCard: plan.startCard, confirm }));
