// The ribbon cable: every strand stands for one layer of the model. That way the
// picture shows how a model is really spread, not just that it is connected.
import type { Share } from "../lib/types";

/** Splits the layers of a model over its cards, in proportion to the memory. */
export function layersPerShare(shares: Share[], layers: number): number[] {
  const total = shares.reduce((a, s) => a + s.miB, 0);
  if (!total) return shares.map(() => 0);
  const exact = shares.map((s) => (s.miB / total) * layers);
  const out = exact.map(Math.floor);
  let left = layers - out.reduce((a, b) => a + b, 0);
  // The largest remainders get the layers that are left over.
  for (const i of exact.map((v, k) => [v - Math.floor(v), k] as const).sort((a, b) => b[0] - a[0]).map((x) => x[1])) {
    if (left-- <= 0) break;
    out[i]!++;
  }
  // A card that only does the last step works too: it takes a strand from the thickest cable.
  shares.forEach((s, i) => {
    const thick = out.indexOf(Math.max(...out));
    if (s.miB > 0 && !out[i] && out[thick]! > 1) { out[i] = 1; out[thick]!--; }
  });
  return out;
}

export interface Point { x: number; y: number }

/** Positions of n strands side by side, centred on x and at most width wide. */
export function comb(x: number, y: number, n: number, width: number, pitch = 3): Point[] {
  const step = Math.min(pitch, width / Math.max(n, 1));
  return Array.from({ length: n }, (_, i) => ({ x: x + (i - (n - 1) / 2) * step, y }));
}

/** Path of strands that leave downwards and arrive from above. */
export const hanging = (from: Point[], to: Point[]) => from.map((a, i) => {
  const b = to[i]!;
  const bend = Math.max((b.y - a.y) * 0.55, 18);
  const f = (v: number) => v.toFixed(1);
  return `M${f(a.x)} ${f(a.y)}C${f(a.x)} ${f(a.y + bend)} ${f(b.x)} ${f(b.y - bend)} ${f(b.x)} ${f(b.y)}`;
});

/** How steep the upper edge of a card runs on the screen, see .gpu in stage.css. */
export const SLOPE = -0.2045;
/** The housing at the end of a cable stands this high above the middle of its socket. */
export const RISE = 21;

/** Where strands enter a housing that sits in the sloping socket of a card. */
export const intoSocket = (points: Point[], middle: number): Point[] => points.map((p) => ({ x: p.x, y: p.y + (p.x - middle) * SLOPE }));
