// Tests of the UI logic that does not need a browser.
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";

vi.stubGlobal("navigator", { language: "de" });
vi.stubGlobal("matchMedia", () => ({ matches: false }));
vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => undefined });

const { sampleOf } = await import("./lib/server");
const { itemOf, pageOf, pages, translate, themes } = await import("./lib/settings");
const { blocksOn } = await import("./machine/MachinePanel");
const { blocksOf, Markdown } = await import("./lib/markdown");
const { renderToStaticMarkup } = await import("react-dom/server");
const { createElement } = await import("react");
const serverModule = await import("./lib/server");
const { layersPerShare } = await import("./machine/cable");
const { Brand } = await import("./lib/brand");
const { choose, chooseTeam } = await import("./pages/choose");
const { platesInRow } = await import("./models/ModelParts");
import de from "./locales/de.json";
import en from "./locales/en.json";
const { OrbitCard } = await import("./machine/OrbitCard");
const { SquadCard } = await import("./machine/SquadCard");
import type { Card, ServerState } from "./lib/types";

const card = (id: string, over: Partial<Card> = {}): Card => ({ id, name: "x", lost: false, link: "", vramTotalMiB: 8192, vramUsedMiB: 0, tempC: 30, powerW: 10, loadPct: 0, voltageV: 1, fanRpm: 1000, ...over });
const state = (over: Partial<ServerState>): ServerState => ({ source: "simulation", scenario: "", scenarios: [], machine: { id: "", name: "", cpuName: "", cpuPct: null, ramTotalMiB: 0, ramUsedMiB: 0, cards: [] }, models: [], loaded: [], jobs: [], plans: [], ...over });

describe("languages", () => {
  it("have the same keys", () => expect(Object.keys(en).sort()).toEqual(Object.keys(de).sort()));
  it("contain every key used in the code", () => {
    const files = readdirSync("src", { recursive: true, encoding: "utf8" }).filter((f) => /\.tsx?$/.test(f) && !f.includes(".test."));
    const used = files.flatMap((f) => [...readFileSync(join("src", f), "utf8").matchAll(/\b(?:t|say)\("([\w.]+)"/g)].map((m) => m[1]!));
    expect(used.length).toBeGreaterThan(20);
    expect(used.filter((k) => !(k in de))).toEqual([]);
  });
  it("use no dashes and no semicolons", () => expect([...Object.values(de), ...Object.values(en)].filter((v) => /[;\u2013\u2014]/.test(v))).toEqual([]));
  it("fill in values", () => expect(translate("de", "palette.load", { name: "Muse" })).toBe("Lade Muse"));
});

describe("address", () => {
  it("lights the menu item that a page belongs to", () => expect([itemOf(pageOf("#modules")), itemOf("chat")]).toEqual(["settings", "chat"]));
  it("names the page", () => expect(["#models", "", "#evil", "#constructor"].map(pageOf)).toEqual(["models", "overview", "overview", "overview"]));
});

describe("themes", () => {
  it("all define the same values", () => {
    const [first, ...rest] = Object.values(themes).map((t) => Object.keys(t.vars).sort());
    expect(Object.keys(themes)).toEqual(expect.arrayContaining(["dark-glass", "light", "high-contrast", "gpu-squad", "orbit"]));
    expect(themes.orbit).toMatchObject({ layout: "orbit", scheme: "light" });
    expect(themes["orbit-dark"]).toMatchObject({ layout: "orbit", scheme: "dark" });
    expect(themes["gpu-squad"]?.layout).toBe("squad");
    rest.forEach((r) => expect(r).toEqual(first));
  });
  it("are the only place with colours", () => {
    const files = readdirSync("src", { recursive: true, encoding: "utf8" }).filter((f) => /\.(tsx?|css)$/.test(f) && !f.includes(".test."));
    expect(files.filter((f) => /#[0-9a-f]{3,8}\b|rgba?\(/i.test(readFileSync(join("src", f), "utf8")))).toEqual([]);
  });
});

describe("contrast", () => {
  const light = (hex: string) => {
    const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
    return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
  };
  const ratio = (a: string, b: string) => { const [x, y] = [light(a), light(b)].sort((p, q) => q - p); return (x! + 0.05) / (y! + 0.05); };
  it("of every text colour is at least 4.5 to 1 on every surface", () => {
    const weak = Object.entries(themes).flatMap(([name, { vars }]) => ["text", "muted", "idle", "work", "good", "warn", "bad"].flatMap((c) =>
      ["glass-solid", "glass-2"].filter((s) => ratio(vars[c]!, vars[s]!) < 4.5).map((s) => `${name}: ${c} on ${s} ${ratio(vars[c]!, vars[s]!).toFixed(2)}`)));
    expect(weak).toEqual([]);
  });
  it("keeps the active Orbit navigation and buttons readable in both schemes", () => {
    for (const id of ["orbit", "orbit-dark"]) {
      const { vars } = themes[id]!;
      expect(ratio(vars["on-accent"]!, vars.idle!)).toBeGreaterThanOrEqual(4.5);
      expect(ratio(vars["on-accent"]!, vars.text!)).toBeGreaterThanOrEqual(4.5);
    }
  });
  it("of the logo is at least 3 to 1 on every surface", () => {
    const weak = Object.entries(themes).flatMap(([name, { vars }]) => ["glass-solid", "glass-2"].filter((s) => ratio(vars.brand!, vars[s]!) < 3).map((s) => `${name}: brand on ${s}`));
    expect(weak).toEqual([]);
  });
});

describe("modules", () => {
  const folder = "../internal/module";
  const known = readdirSync(folder, { withFileTypes: true }).filter((d) => d.isDirectory()).map((d) => JSON.parse(readFileSync(join(folder, d.name, "modul.json"), "utf8")) as { id: string; seite: string; nutzt: string[]; name: Record<"de" | "en", string>; kurz: Record<"de" | "en", string>; daten: Record<"de" | "en", string> });
  it("have a page, and a text for everything they use", () => {
    expect(known.length).toBeGreaterThan(0);
    for (const m of known) {
      expect(pages).toContain(m.seite);
      expect([...m.nutzt.map((u) => `modules.use.${u}`), `modules.busy.${m.id}`].filter((k) => !(k in de))).toEqual([]);
    }
  });
  it("take their page out of the menu", async () => {
    const store = await import("./lib/store");
    const spy = vi.spyOn(store, "useStore").mockImplementation((source, pick) => pick(source.get()));
    serverModule.server.set({ info: { hidden: ["pictures"] } as never });
    expect(serverModule.usePages()).toEqual(pages.filter((p) => p !== "pictures"));
    serverModule.server.set({ info: {} as never }); // a server before modules
    expect(serverModule.usePages()).toEqual([...pages]);
    const { ModulePanel } = await import("./pages/ModulesPage");
    const m = { ...known[0]!, short: known[0]!.kurz, data: known[0]!.daten, version: "1.0.0", license: "MIT", page: "pictures", uses: known[0]!.nutzt, diskMiB: 8192, ramMiB: null, vramMiB: 7400, on: true, ready: false };
    const show = (admin: boolean) => renderToStaticMarkup(createElement(ModulePanel, { of: m, admin, busy: false, onTurn: () => undefined }));
    expect(show(true)).toContain('role="radiogroup"');
    expect(show(true)).toContain(de["modules.unmeasured"]);
    expect(show(true)).toContain(de["modules.notReady"]);
    expect(show(false)).not.toContain("<button");
    serverModule.server.set({ info: null });
    spy.mockRestore();
  });
});

describe("a page with a mistake", () => {
  it("shows a way out instead of nothing", async () => {
    const { Boundary } = await import("./lib/Boundary");
    expect(renderToStaticMarkup(createElement(Boundary, null, "fine"))).toBe("fine");
    const broken = new Boundary({ children: "never" });
    broken.state = Boundary.getDerivedStateFromError();
    expect(renderToStaticMarkup(broken.render() as never)).toContain(de["crash.reload"]);
  });
});

describe("logo", () => {
  it("says its name, or is skipped by screen readers", () => {
    expect(renderToStaticMarkup(createElement(Brand, { name: "GPUSquad" }))).toMatch(/^<svg[^>]* role="img" aria-label="GPUSquad"/);
    expect(renderToStaticMarkup(createElement(Brand))).toMatch(/^<svg[^>]* aria-hidden="true"/);
  });
  it("has every symbol that the page names", () => {
    const named = [...readFileSync("index.html", "utf8").matchAll(/href="(\/icons\/[^"]+)"/g)].map((m) => m[1]!);
    expect(named.length).toBe(4);
    expect(named.filter((f) => !existsSync(join("public", f)))).toEqual([]);
  });
});

describe("GPU.Squad and Orbit", () => {
  // Static rendering has no browser subscription. Read the current settings once.
  beforeAll(async () => {
    const store = await import("./lib/store");
    vi.spyOn(store, "useStore").mockImplementation((source, pick) => pick(source.get()));
  });
  afterAll(() => { vi.restoreAllMocks(); });

  const orbit = (values: Partial<Card>, props = {}) => renderToStaticMarkup(createElement(OrbitCard, {
    card: card("chip", values), number: 1, blocks: [], rate: 0, ...props,
  }));
  it("labels the Orbit forecast and keeps the measured value in the dialog", () => {
    const html = orbit({ vramUsedMiB: 2048 }, { preview: { cardId: "chip", miB: 4096 }, layers: 12 });
    expect(html).toContain('data-drop="chip"');
    expect(html).toContain('data-preview="true"');
    expect(html).toContain("width:50%");
    expect(html).toContain(de["orbit.preview"]);
    expect(html).toContain("12 Schichten");
    expect(html).toContain('aria-haspopup="dialog"');
    expect(html.split("<dialog")[1]).toContain("2,0");
  });
  it("warns about a stopped fan and disables unavailable Orbit targets", () => {
    expect(orbit({ fanRpm: 0, tempC: 70 })).toContain(de["card.still"]);
    const asleep = orbit({ asleep: true, vramUsedMiB: null, loadPct: null }, { preview: { cardId: "chip", miB: 4096 }, layers: 12 });
    expect(asleep).toContain('data-drop="chip"');
    expect(asleep).toContain("12 Schichten");
    for (const status of [{ lost: true }, { away: true }]) {
      const html = orbit({ ...status, vramTotalMiB: null, fanRpm: null, loadPct: null });
      expect(html).not.toContain("data-drop");
      expect(html).not.toMatch(/NaN|Infinity/);
    }
  });

  const render = (values: Partial<Card>, props = {}) => renderToStaticMarkup(createElement(SquadCard, {
    card: card("gpu1", values), number: 1, blocks: [], rate: 0, ...props,
  }));
  it("keeps the drop target and shows the planned share separately from current use", () => {
    const html = render({ vramUsedMiB: 2048 }, { preview: { cardId: "gpu1", miB: 4096 }, layers: 12 });
    expect(html).toContain('data-drop="gpu1"');
    expect(html).toContain('data-socket="gpu1"');
    expect(html).toContain('width:25%');
    expect(html).toContain('width:50%');
    expect(html).toContain('12 Schichten');
  });
  it("reports a stopped fan and keeps it still while working", () => {
    const html = render({ fanRpm: 0, tempC: 70, loadPct: 84 });
    expect(html).toContain('data-work="true"');
    expect(html).toContain(de["card.still"]);
    expect(html).toContain("animation:none");
  });
  it("does not present a lost card as a target or invent missing readings", () => {
    const html = render({ lost: true });
    expect(html).toContain(de["card.lost"]);
    expect(html).not.toContain("data-drop");
    const away = render({ away: true, vramTotalMiB: null, fanRpm: null, loadPct: null });
    expect(away).toContain(de["machine.away"]);
    expect(away).not.toMatch(/NaN|Infinity/);
  });
});

describe("answers of models", () => {
  it("are split into text, lists and code", () => expect(blocksOf("Hallo\n\n- a\n- b\n\n```sh\nls\n```\nEnde").map((b) => [b.kind, b.lang, b.body])).toEqual([["text", "", "Hallo"], ["list", "", "- a\n- b"], ["code", "sh", "ls"], ["text", "", "Ende"]]));
  it("show an unfinished code block while it streams in", () => expect(blocksOf("```py\nx = 1")).toEqual([{ kind: "code", lang: "py", body: "x = 1" }]));
});

describe("cable", () => {
  it("has exactly one strand per layer", () => {
    const shares = [{ cardId: "a", miB: 5900 }, { cardId: "b", miB: 5600 }, { cardId: "c", miB: 5500 }];
    expect(layersPerShare(shares, 52)).toEqual([18, 17, 17]);
  });
  it("show every card that takes part", () => {
    const shares = [469, 12896, 4110].map((miB, i) => ({ cardId: String(i), miB }));
    expect(layersPerShare(shares, 24)).toEqual([1, 17, 6]);
    expect(layersPerShare([{ cardId: "a", miB: 0 }, { cardId: "b", miB: 5 }], 3)).toEqual([0, 3]);
  });
});

describe("readings", () => {
  it("never turn missing values into zero", () => {
    const lost = card("a", { lost: true, tempC: null, powerW: null, loadPct: null });
    expect(sampleOf(state({ machine: { ...state({}).machine, cards: [lost] } }), 1)).toEqual([1, null, null, null]);
    expect(sampleOf(state({ machine: { ...state({}).machine, cards: [lost, card("b")] } }), 1)).toEqual([1, 10, 30, 0]);
  });
  it("fill the cards in order while loading", () => {
    const s = state({ jobs: [{ id: 1, kind: "load", modelId: "m", title: "", unit: "MiB", error: "", done: 1500, total: 2000, shares: [{ cardId: "a", miB: 1000 }, { cardId: "b", miB: 1000 }] }] });
    expect(blocksOn("a", s)[0]?.miB).toBe(1000);
    expect(blocksOn("b", s)[0]?.miB).toBe(500);
    const far = { ...s, machine: { ...s.machine, cards: [card("a"), card("b", { net: true })] } };
    expect(blocksOn("b", far)[0]?.miB).toBe(1000);
    expect(blocksOn("a", far)[0]?.miB).toBe(500);
  });
});

describe("answers of models", () => {
  const kinds = (text: string) => blocksOf(text).map((b) => b.kind);
  it("show tables", () => {
    const table = "| Monat | kWh |\n|---|---:|\n| März | 780 |";
    expect(blocksOf(`Rechnung:\n${table}\n\nFertig`)).toEqual([{ kind: "text", body: "Rechnung:", lang: "" }, { kind: "table", body: table, lang: "" }, { kind: "text", body: "Fertig", lang: "" }]);
    expect(kinds("a | b sind zwei Zeichen\nund weiter")).toEqual(["text"]);
  });
  it("need no empty lines between their parts", () => expect(kinds("## Titel\nText\n- eins\n- zwei\n1. drei\n---\nEnde")).toEqual(["head", "text", "list", "numbers", "text"]));
  it("keep an indented line with its item", () => expect(blocksOf("- eins\n  geht weiter\n- zwei")[0]!.body).toBe("- eins geht weiter\n- zwei"));
});

describe("an update of the server", () => {
  const { isOutdated } = serverModule;
  it("is noticed by the name of the script", () => expect(isOutdated("/assets/index-a.js", '<script src="/assets/index-b.js">')).toBe(true));
  it("never reloads the same page or an error page", () => expect([isOutdated("/assets/index-a.js", '<script src="/assets/index-a.js">'), isOutdated("/assets/index-a.js", "Bad gateway"), isOutdated(null, "/assets/index-b.js")]).toEqual([false, false, false]));
});

describe("bold text", () => {
  it("shows code inside bold text as code", () => {
    expect(renderToStaticMarkup(createElement(Markdown, { text: "Liegt als **`a/index.html`** da" }))).toContain("<strong><code>a/index.html</code></strong>");
  });
});

describe("a hot card with a still fan", () => {
  it("raises the alarm, but not when it is cool, turns or says nothing", async () => {
    const { fanStill } = await import("./machine/GraphicsCard");
    const seen = [{ tempC: 73, fanRpm: 0 }, { tempC: 45, fanRpm: 0 }, { tempC: 73, fanRpm: 1200 }, { tempC: 73, fanRpm: null }].map((over) => fanStill(card("a", over)));
    expect(seen).toEqual([true, false, false, false]);
  });
});

describe("plates in the overview", () => {
  it("fill a wide screen and leave room on a small one", () => {
    expect(platesInRow(2510, 4)).toBe(5);
    expect(platesInRow(1390, 4)).toBe(2);
    expect(platesInRow(1390, 0)).toBe(4);
    expect(platesInRow(9000, 0)).toBe(6);
  });
});

describe("the model of a conversation", () => {
  const here = [{ id: "qwen", name: "Qwen" }, { id: "nemo", name: "Nemo" }];
  const far = [{ id: "source:1", name: "Far" }, { id: "chatgpt:2:gpt", name: "Plan" }];
  it("never becomes an external one by itself", () => {
    expect(choose("", "qwen", far)).toBe("");
    expect(choose("qwen", "source:1", far)).toBe("");
    expect(choose("", "", far)).toBe("");
    expect(choose("", "gone", [...far, ...here])).toBe("qwen");
    expect(choose("", "source:9", [...far, ...here])).toBe("qwen");
  });
  it("may be an external one that somebody has chosen", () => {
    expect(choose("source:1", "qwen", [...here, ...far])).toBe("source:1");
    expect(choose("chatgpt:2", "", [...here, ...far])).toBe("chatgpt:2:gpt");
    expect(choose("", "source:1", [...here, ...far])).toBe("source:1");
  });
  it("is the same for teams", () => {
    expect(chooseTeam(undefined, [...far, ...here])).toEqual({ lead: "qwen", members: ["qwen", "nemo"] });
    expect(chooseTeam(undefined, far)).toEqual({ lead: "", members: [] });
    expect(chooseTeam({ lead: "gone", members: ["source:1", "gone"] }, far)).toEqual({ lead: "", members: ["source:1"] });
    expect(chooseTeam({ lead: "source:1", members: ["source:1", "qwen"] }, [...here, ...far])).toEqual({ lead: "source:1", members: ["source:1", "qwen"] });
  });
});
