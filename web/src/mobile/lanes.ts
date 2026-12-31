// The ribbon cable on phones: it runs down the left edge like a line on a map and
// bends into every card that holds a part of the model. All measures in px.
import { layersPerShare } from "../machine/cable";
import type { Share } from "../lib/types";

/** The distance of two strands, and of two cables. */
export const PITCH = 1.7;
const GAP = 4;
/** So many strands fit beside the cards, shared by all models. */
const STRANDS = 18;

export interface Strip { id: string; tone: number; work: boolean; shares: Share[] }
/** place is the row of the card. The strands of a stop stand side by side from first on. */
export interface Stop { cardId: string; first: number; count: number }
export interface Lane { id: string; tone: number; work: boolean; x: number; strands: number; stops: Stop[] }

/** Gives every model a lane. Its strands are divided like its layers, and the
 * innermost ones leave first, so that no strand of a cable crosses another. */
export function lanesOf(strips: Strip[], cards: string[]): Lane[] {
  let x = PITCH;
  return strips.map(({ id, tone, work, shares }) => {
    const here = shares.filter((s) => cards.includes(s.cardId)).sort((a, b) => cards.indexOf(a.cardId) - cards.indexOf(b.cardId));
    const strands = here.length && Math.max(here.length, 2, Math.floor(STRANDS / strips.length));
    let left: number = strands;
    const stops = layersPerShare(here, strands).map((count, i) => ({ cardId: here[i]!.cardId, first: (left -= count), count })).filter((s) => s.count > 0);
    const lane = { id, tone, work, x, strands, stops };
    if (strands) x += strands * PITCH + GAP;
    return lane;
  });
}

/** How much room all lanes need. */
export const widthOf = (lanes: Lane[]) => Math.max(0, ...lanes.map((l) => (l.strands ? l.x + l.strands * PITCH : 0)));

/** One strand: out of the model to the left, down, and to the right into a card. */
export function strandPath(x: number, from: { x: number; y: number }, to: { x: number; y: number }): string {
  const r = Math.max(0, Math.min(9, (to.y - from.y) / 2, from.x - x, to.x - x));
  const f = (v: number) => v.toFixed(1);
  return `M${f(from.x)} ${f(from.y)}H${f(x + r)}Q${f(x)} ${f(from.y)} ${f(x)} ${f(from.y + r)}V${f(to.y - r)}Q${f(x)} ${f(to.y)} ${f(x + r)} ${f(to.y)}H${f(to.x)}`;
}

/** All strands of a lane. head and card say where the middle of a plug is. */
export function drawLane(lane: Lane, head: { x: number; y: number }, card: (id: string) => { x: number; y: number } | undefined): { even: string; odd: string } {
  const lines = ["", ""];
  for (const stop of lane.stops) {
    const to = card(stop.cardId);
    if (!to) continue;
    for (let i = 0; i < stop.count; i++) {
      const k = stop.first + i;
      // The outer strand of a bend is on top at the model and lowest at the card.
      const from = { x: head.x, y: head.y + (k - (lane.strands - 1) / 2) * PITCH };
      lines[k % 2] += strandPath(lane.x + k * PITCH, from, { x: to.x, y: to.y + ((stop.count - 1) / 2 - i) * PITCH });
    }
  }
  return { even: lines[0]!, odd: lines[1]! };
}
