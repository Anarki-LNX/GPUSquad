// What a card is doing and what is wrong with it, in one word each.
import { fanStill, type Block } from "../machine/GraphicsCard";
import { blocksOn } from "../machine/MachinePanel";
import { HOT } from "../nav/Navigation";
import type { Fleet } from "../lib/fleet";
import type { Card } from "../lib/types";

export interface Word { key: string; tone: "bad" | "warn" | "work" | "idle" | "rest" }

/** The most important trouble of a card, if there is any. */
export function troubleOf(card: Card): Word | undefined {
  if (card.lost) return { key: "phone.lost", tone: "bad" };
  if (card.away) return { key: "machine.away", tone: "bad" };
  if (fanStill(card)) return { key: "phone.still", tone: "bad" };
  if ((card.tempC ?? 0) >= HOT) return { key: "phone.hot", tone: "bad" };
  if (card.fanFailed) return { key: "phone.fanFailed", tone: "warn" };
}

/** What a card does now. Silent for a card that does not answer. */
export function doingOf(card: Card, state: Fleet, blocks: Block[] = blocksOn(card.id, state)): Word | undefined {
  if (card.lost || card.away) return undefined;
  if (state.painters.some((p) => p.paint?.shares.some((s) => s.cardId === card.id))) return { key: "card.painting", tone: "work" };
  if (state.jobs.some((j) => j.kind === "load" && !j.error && j.shares.some((s) => s.cardId === card.id))) return { key: "card.fills", tone: "work" };
  if (blocks.some((b) => b.work) || (card.loadPct ?? 0) > 5) return { key: "phone.works", tone: "work" };
  if (blocks.length) return { key: "phone.taken", tone: "idle" };
  if (card.asleep) return { key: "card.asleep", tone: "rest" };
  if (card.reserved) return { key: "painter.kept", tone: "rest" };
  return { key: "rates.free", tone: "rest" };
}
