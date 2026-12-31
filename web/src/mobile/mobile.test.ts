// Tests of what the phone view works out by itself.
import { describe, expect, it, vi } from "vitest";
import type { Fleet } from "../lib/fleet";
import type { Card, Plan } from "../lib/types";

vi.stubGlobal("navigator", { language: "de" });
vi.stubGlobal("matchMedia", () => ({ matches: false }));
vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => undefined });

const { drawLane, lanesOf, PITCH, strandPath, widthOf } = await import("./lanes");
const { doingOf, troubleOf } = await import("./cards");
const { roomAbove } = await import("./keyboard");
const { arrow, held, typed, withHeld } = await import("./keys");
const { tabOf } = await import("./ProjectParts");
const { waiting } = await import("./LoadSheet");

const card = (id: string, over: Partial<Card> = {}): Card => ({ id, name: "x", lost: false, link: "", vramTotalMiB: 8192, vramUsedMiB: 0, tempC: 30, powerW: 10, loadPct: 0, voltageV: 1, fanRpm: 1000, ...over });
const model = (id: string) => ({ id, name: id, quant: "", license: "", weightsMiB: 1000, tableMiB: 0, contextMiB: 0, ramMiB: 0, layers: 10, installed: true });
const fleet = (over: Partial<Fleet> = {}): Fleet => ({ source: "simulation", scenario: "", scenarios: [], machine: { id: "", name: "", cpuName: "", cpuPct: null, ramTotalMiB: 0, ramUsedMiB: 0, cards: [] }, models: [model("m")], loaded: [], jobs: [], plans: [], painters: [], ...over });
const share = (cardId: string, miB = 100) => ({ cardId, miB });

describe("the cable on a phone", () => {
  const strip = (id: string, ...cards: string[]) => ({ id, tone: 0, work: false, shares: cards.map((c) => share(c)) });
  it("leaves nothing out and lets the first card take the inner strands", () => {
    const [lane] = lanesOf([strip("m", "c", "a", "b")], ["a", "b", "c"]);
    expect(lane!.stops).toEqual([{ cardId: "a", first: 12, count: 6 }, { cardId: "b", first: 6, count: 6 }, { cardId: "c", first: 0, count: 6 }]);
  });
  it("keeps models apart and gives every card a strand", () => {
    const cards = ["a", "b", "c", "d", "e", "f", "g", "h"];
    const lanes = lanesOf([strip("m", ...cards), strip("n", "a"), strip("o", "b")], cards);
    expect(lanes[0]!.stops.map((s) => s.count)).toEqual(cards.map(() => 1));
    expect(lanes[1]!.x).toBeGreaterThan(lanes[0]!.x + (lanes[0]!.strands - 1) * PITCH);
    expect(widthOf(lanes)).toBeLessThan(50);
  });
  it("needs no room without cards", () => expect([widthOf([]), widthOf(lanesOf([strip("m"), strip("n", "gone")], ["a"]))]).toEqual([0, 0]));
  it("draws one line for each strand and none for a card that is not there", () => {
    const [lane] = lanesOf([strip("m", "a", "b")], ["a", "b"]);
    const { even, odd } = drawLane(lane!, { x: 40, y: 20 }, (id) => (id === "a" ? { x: 40, y: 200 } : undefined));
    expect((even + odd).match(/M/g)).toHaveLength(9);
    expect(strandPath(5, { x: 40, y: 20 }, { x: 40, y: 200 })).toBe("M40.0 20.0H14.0Q5.0 20.0 5.0 29.0V191.0Q5.0 200.0 14.0 200.0H40.0");
  });
});

describe("the words at a card", () => {
  it("name the worst trouble", () => {
    const seen = [{ lost: true, away: true }, { away: true }, { tempC: 85, fanRpm: 0 }, { tempC: 85 }, { fanFailed: true }, {}].map((over) => troubleOf(card("a", over))?.key);
    expect(seen).toEqual(["phone.lost", "machine.away", "phone.still", "phone.hot", "phone.fanFailed", undefined]);
  });
  it("say what it does", () => {
    const loaded = (working: boolean) => fleet({ loaded: [{ modelId: "m", shares: [share("a")], tokensPerSecond: null, working }] });
    const job = { id: 1, kind: "load" as const, modelId: "m", title: "", done: 0, total: 100, unit: "MiB" as const, shares: [share("a")], error: "" };
    const paint = fleet({ painters: [{ id: "painter", name: "p", needMiB: 1, cards: [], paint: { name: "p", step: 1, steps: 2, shares: [share("a")] } }] });
    const say = (state: Fleet, over: Partial<Card> = {}) => doingOf(card("a", over), state)?.key;
    expect([say(paint), say(fleet({ jobs: [job] })), say(fleet({ jobs: [{ ...job, error: "x" }] })), say(loaded(true)), say(loaded(false)), say(fleet(), { asleep: true }), say(fleet(), { reserved: true }), say(fleet()), say(fleet(), { lost: true })])
      .toEqual(["card.painting", "card.fills", "rates.free", "phone.works", "phone.taken", "card.asleep", "painter.kept", "rates.free", undefined]);
  });
});

describe("the keyboard of a phone", () => {
  it("only counts while somebody writes", () => {
    expect(roomAbove({ inner: 800, seen: 800, tallest: 800, field: true })).toEqual({ open: false, height: "" });
    expect(roomAbove({ inner: 800, seen: 480, tallest: 800, field: false }).open).toBe(false);
  });
  it("makes the page smaller only where the phone does not", () => {
    expect(roomAbove({ inner: 480, seen: 480, tallest: 800, field: true })).toEqual({ open: true, height: "" });
    expect(roomAbove({ inner: 800, seen: 480, tallest: 800, field: true })).toEqual({ open: true, height: "480px" });
  });
});

describe("extra keys of the terminal", () => {
  it("send what a real keyboard sends", () => {
    const ctrl = { ctrl: true, alt: false };
    expect([withHeld("c", ctrl), withHeld("Z", ctrl), withHeld("[", ctrl), withHeld(" ", ctrl), withHeld("1", ctrl), withHeld("\x1b[A", ctrl)]).toEqual(["\x03", "\x1a", "\x1b", "\0", "1", "\x1b[A"]);
    expect([withHeld("b", { ctrl: false, alt: true }), arrow("A", false), arrow("A", true)]).toEqual(["\x1bb", "\x1b[A", "\x1bOA"]);
  });
  it("hold Ctrl for one letter", () => {
    held.set({ ctrl: true });
    expect([typed("c"), typed("c")]).toEqual(["\x03", "c"]);
  });
});

describe("a project on a phone", () => {
  it("shows a text in the file, whatever was open before", () => expect([tabOf("file", "files"), tabOf("file", "timeline"), tabOf("files", "stand"), tabOf("preview", "stand"), tabOf("talk", "preview")]).toEqual(["stand", "timeline", "files", "preview", "stand"]));
});

describe("loading without dragging", () => {
  it("offers what fits first and nothing that is loaded", () => {
    const plan = (modelId: string, verdict: Plan["verdict"], displaces: string[] = []): Plan => ({ modelId, startCard: "", verdict, reason: "", shares: [], displaces });
    const state = fleet({ models: ["big", "swap", "good", "tight", "on"].map(model), loaded: [{ modelId: "on", shares: [], tokensPerSecond: null }], plans: [plan("big", "no"), plan("swap", "good", ["on"]), plan("good", "good"), plan("tight", "tight")] });
    expect(waiting(state).map((m) => m.id)).toEqual(["good", "swap", "tight", "big"]);
  });
});
