// What the parts of the UI ask about the state of the machine.
import type { Loaded, Paint, Painter, ServerState } from "./types";

/** The model for pictures, also while it paints. */
export interface PainterOf extends Painter { id: string; paint: Paint | null }
export interface Fleet extends ServerState { painters: PainterOf[] }

/** Whether a model has something to do. While it reads, there is no speed yet. */
export const atWork = (l: Loaded) => l.working || l.tokensPerSecond !== null;

/** Adds the model for pictures in the form of the others. */
export function join(s: ServerState): Fleet {
  const some = s.painter || s.paint;
  return { ...s, painters: some ? [{ name: s.paint?.name ?? s.painter!.name, needMiB: s.painter?.needMiB ?? 0, cards: s.painter?.cards ?? [], reserved: s.painter?.reserved ?? "", blockers: s.painter?.blockers ?? [], id: "painter", paint: s.paint ?? null }] : [] };
}
