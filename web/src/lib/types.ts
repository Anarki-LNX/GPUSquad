// The data the server sends. The binding description is docs/SCHNITTSTELLE.md.
export type Verdict = "good" | "tight" | "no" | "unknown";
export interface Card {
  id: string; name: string; lost: boolean; asleep?: boolean; away?: boolean; net?: boolean; place?: string; fanSet?: boolean; fanMin?: number; fanFailed?: boolean; reserved?: boolean; link: string;
  vramTotalMiB: number | null; vramUsedMiB: number | null;
  tempC: number | null; powerW: number | null; loadPct: number | null; voltageV: number | null; fanRpm: number | null;
}
export interface Share { cardId: string; miB: number }
export interface Model {
  id: string; name: string; quant: string; license: string; weightsMiB: number;
  tableMiB: number; contextMiB: number; ramMiB: number; layers: number; installed: boolean;
  /** Tokens that an extra layer guesses at once, only where the file has one. */
  ahead?: number; canAhead?: boolean; here?: boolean;
}
export interface Loaded { modelId: string; shares: Share[]; tokensPerSecond: number | null; working?: boolean }
/** The picture that is being painted. Step 0 means that the description is read. */
export interface Paint { name: string; step: number; steps: number; shares: Share[] }
/** The model for pictures, and which cards it would take now. */
export interface Painter { name: string; needMiB: number; cards: string[]; reserved?: string; blockers?: string[] }
export interface Job {
  id: number | string; kind: "load" | "download" | "benchmark"; modelId: string; title: string;
  done: number; total: number; unit: "MiB" | "%"; shares: Share[]; error: string;
}
export interface Plan { modelId: string; startCard: string; verdict: Verdict; reason: string; shares: Share[]; displaces: string[] }
/** Another computer at home that lends its graphics cards. */
export interface NetMachine { id: number; name: string; address: string; online: boolean; cards: string[]; sealed?: boolean }
export interface ServerState {
  net?: NetMachine[];
  source: "simulation" | "real"; scenario: string; scenarios: string[];
  machine: { id: string; name: string; cpuName: string; cpuPct: number | null; ramTotalMiB: number; ramUsedMiB: number; cards: Card[] };
  models: Model[]; loaded: Loaded[]; jobs: Job[]; plans: Plan[];
  painting?: string[]; // cards that paint a picture; older versions do not say it
  paint?: Paint | null; painter?: Painter | null;
}
export interface User { id: string | number; name: string; role: "admin" | "user"; terminal: boolean; account?: string; system?: string }
export interface Info { name: string; version: string; simulated: boolean; setupNeeded: boolean; secure: boolean; power: boolean; accounts: boolean; user: User | null; /** Pages of modules that are switched off. */ hidden?: string[] }
