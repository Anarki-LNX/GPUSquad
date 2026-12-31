import { describe, expect, it } from "vitest";
import { firstOf } from "../mobile/bar";
import { Numbers } from "./play";
import { whole } from "./record";
import { Ear, loudness, shown } from "./silence";

const step = 0.025;
/** Plays levels in decibels and says when and how it ended. */
function listen(...parts: [seconds: number, level: number | ((time: number) => number)][]): [string, number] {
  const ear = new Ear();
  let time = 0;
  for (const [seconds, level] of parts) for (let s = 0; s < seconds; s += step) {
    time += step;
    const verdict = ear.hear(typeof level === "number" ? level : level(time), step);
    if (verdict === "end" || verdict === "nothing") return [verdict, time];
  }
  return ["goes on", time];
}
// Words with short gaps between them, as people speak.
const words = (loud: number, low: number) => (time: number) => (time % 0.5 < 0.38 ? loud : low);
const fans = (time: number) => -38 + Math.sin(time * 40) * 1.5;

describe("the end of a sentence", () => {
  it("comes one second after the last word", () => {
    const [how, when] = listen([1, -65], [3, words(-25, -60)], [5, -65]);
    expect(how).toBe("end");
    expect(when).toBeGreaterThan(4.6);
    expect(when).toBeLessThan(5.4);
  });
  it("is found beside loud fans too", () => {
    const [how, when] = listen([1, fans], [4, (t) => Math.max(fans(t), words(-18, -80)(t))], [5, fans]);
    expect(how).toBe("end");
    expect(when).toBeGreaterThan(5.4);
    expect(when).toBeLessThan(6.8);
  });
  it("is found when somebody speaks at once", () => expect(listen([3, words(-22, -58)], [3, -62])[0]).toBe("end"));
  it("does not come in a short pause", () => expect(listen([2, words(-25, -60)], [0.7, -62], [2, words(-25, -60)])[0]).toBe("goes on"));
  it("is not a knock on the table", () => {
    expect(listen([1, -65], [0.1, -10], [10, -65])[0]).toBe("nothing");
    expect(listen([10, fans])[0]).toBe("nothing");
    expect(listen([10, -100])[0]).toBe("nothing");
  });
});

describe("sound", () => {
  it("has a loudness", () => {
    expect(loudness(new Float32Array(10))).toBe(-100);
    expect(loudness(new Float32Array(10).fill(0.5))).toBeCloseTo(-6.02, 1);
    expect([shown(-100), shown(0)]).toEqual([0, 1]);
  });
  it("becomes whole numbers and back, also in odd pieces", () => {
    const bytes = new Uint8Array(whole(new Float32Array([0, 1, -1, 2, 0.5])));
    const back = new Numbers();
    const list = [bytes.slice(0, 1), bytes.slice(1, 4), bytes.slice(4, 4), bytes.slice(4, 9), bytes.slice(9)].flatMap((b) => [...back.read(b)]);
    expect(list.map((v) => Math.round(v * 100) / 100)).toEqual([0, 1, -1, 1, 0.5]);
  });
});

const pages = ["overview", "models", "chat", "voice", "pictures", "projects"] as const;
describe("the bar of the phone", () => {
  it("has room for speaking only with the module", () => {
    expect(firstOf([...pages])).toEqual(["overview", "chat", "voice", "projects"]);
    expect(firstOf(pages.filter((p) => p !== "voice"))).toEqual(["overview", "chat", "models", "projects"]);
  });
});
