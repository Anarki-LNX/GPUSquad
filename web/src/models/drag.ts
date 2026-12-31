// Dragging a model with mouse, pen or finger. Pointer events work on phones,
// the drag and drop built into browsers does not.
import type { PointerEvent } from "react";
import { requestLoad } from "../lib/server";
import { createStore } from "../lib/store";

/** over is a card id, "" for the machine in general, or null for nowhere. */
export const drag = createStore<{ modelId: string | null; over: string | null }>({ modelId: null, over: null });
/** Position of the pointer and the place where the cable leaves the model. */
export const hand: { x: number; y: number; origin: Element | null; move: () => void } = { x: 0, y: 0, origin: null, move: () => {} };

/** Starts dragging as soon as the pointer has moved a little. */
export function startDrag(modelId: string, e: PointerEvent<HTMLElement>): void {
  if (e.button !== 0 || (e.target as Element).closest("button:not([data-grip]), a, input")) return;
  const { clientX, clientY, pointerId } = e;
  const origin = e.currentTarget.querySelector("[data-grip]");
  let active = false;
  // Words marked elsewhere: the browser would start its own drag and take them along.
  const still = (d: Event) => d.preventDefault();
  getSelection()?.removeAllRanges();
  const move = (m: globalThis.PointerEvent) => {
    if (m.pointerId !== pointerId) return;
    if (!active && Math.hypot(m.clientX - clientX, m.clientY - clientY) < 5) return;
    hand.x = m.clientX;
    hand.y = m.clientY;
    if (!active) {
      active = true;
      hand.origin = origin;
      document.body.classList.add("dragging");
      drag.set({ modelId });
    }
    const target = document.elementFromPoint(m.clientX, m.clientY)?.closest<HTMLElement>("[data-drop]");
    const over = target ? target.dataset.drop! : null;
    if (over !== drag.get().over) drag.set({ over });
    hand.move();
  };
  const end = (drop: boolean) => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
    window.removeEventListener("pointercancel", cancel);
    window.removeEventListener("keydown", key);
    window.removeEventListener("dragstart", still);
    document.body.classList.remove("dragging");
    const { over } = drag.get();
    drag.set({ modelId: null, over: null });
    if (drop && active && over !== null) requestLoad(modelId, over);
  };
  const up = (u: globalThis.PointerEvent) => u.pointerId === pointerId && end(true);
  const cancel = () => end(false);
  const key = (k: KeyboardEvent) => k.key === "Escape" && end(false);
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
  window.addEventListener("pointercancel", cancel);
  window.addEventListener("keydown", key);
  window.addEventListener("dragstart", still);
}
