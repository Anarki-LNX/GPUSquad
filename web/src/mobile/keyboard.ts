// Keeps the page above the keyboard of a phone. Android makes the page smaller by
// itself, see index.html. An iPhone lays the keyboard over it and moves the page.

interface View { inner: number; seen: number; tallest: number; field: boolean }

/** Whether the keyboard is open, and how high the page has to be, "" for all of the window. */
export function roomAbove({ inner, seen, tallest, field }: View): { open: boolean; height: string } {
  const open = field && tallest - seen > 120;
  return { open, height: open && inner - seen > 40 ? `${Math.round(seen)}px` : "" };
}

const inField = () => document.activeElement?.matches("textarea, input:not([type=checkbox], [type=radio]), [contenteditable]") ?? false;

/** Follows the keyboard until the returned function is called. */
export function followKeyboard(): () => void {
  const v = window.visualViewport;
  if (!v) return () => {};
  const root = document.documentElement;
  let tallest = 0;
  let width = 0;
  const look = () => {
    if (v.scale > 1.05) return; // zoomed in by hand
    if (v.width !== width) { width = v.width; tallest = 0; } // turned
    tallest = Math.max(tallest, v.height);
    const { open, height } = roomAbove({ inner: innerHeight, seen: v.height, tallest, field: inField() });
    root.toggleAttribute("data-typing", open);
    root.style.setProperty("--seen", height || "100dvh");
    root.style.setProperty("--shift", height ? `${Math.round(v.offsetTop)}px` : "0px");
  };
  const later = () => requestAnimationFrame(look); // the next field has the focus by then
  look();
  v.addEventListener("resize", look);
  v.addEventListener("scroll", look);
  document.addEventListener("focusin", later);
  document.addEventListener("focusout", later);
  return () => {
    v.removeEventListener("resize", look);
    v.removeEventListener("scroll", look);
    document.removeEventListener("focusin", later);
    document.removeEventListener("focusout", later);
    root.removeAttribute("data-typing");
    root.style.removeProperty("--seen");
    root.style.removeProperty("--shift");
  };
}
