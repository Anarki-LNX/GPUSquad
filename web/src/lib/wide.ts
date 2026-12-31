// Whether there is room for several panels, and what follows from it on phones.
import { useSyncExternalStore, type KeyboardEvent } from "react";

const query = matchMedia("(min-width: 900px)");
const touch = matchMedia("(pointer: coarse)");
const watch = (l: () => void) => (query.addEventListener("change", l), () => query.removeEventListener("change", l));

export const isWide = () => query.matches;
/** True on screens with room for several panels side by side. */
export const useWide = () => useSyncExternalStore(watch, isWide);

/** Enter sends, with Shift it starts a new line. The keyboard of a phone has no
 * Shift for that, so there Enter always starts a new line and the button sends. */
export const sends = (e: KeyboardEvent) => e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing && (isWide() || !touch.matches);
