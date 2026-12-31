// The window with details that follows the mouse over a chart.
import type uPlot from "uplot";

export interface Detail { name: string; value: string; color?: string }

/** Options for a chart that shows details. tell describes the point under the mouse. */
export function hover(tell: (index: number) => { title: string; lines: Detail[] }): Pick<uPlot.Options, "cursor" | "plugins"> {
  let window: HTMLDivElement | undefined;
  const show = (u: uPlot) => {
    if (!window) return;
    const { idx, left } = u.cursor;
    window.hidden = idx == null || left == null || left < 0;
    if (window.hidden) return;
    const { title, lines } = tell(idx!);
    const head = document.createElement("b");
    head.textContent = title;
    window.replaceChildren(head, ...lines.map((l) => {
      const row = document.createElement("p");
      const mark = document.createElement("i");
      const name = document.createElement("span");
      const value = document.createElement("strong");
      if (l.color) mark.style.background = l.color;
      name.textContent = l.name;
      value.textContent = l.value;
      row.append(mark, name, value);
      return row;
    }));
    // Beside the mouse, on the other side where the page ends.
    const at = u.over.getBoundingClientRect();
    const x = at.left + left!;
    const wide = window.offsetWidth;
    window.style.left = `${x + 16 + wide > innerWidth ? x - wide - 16 : x + 16}px`;
    window.style.top = `${Math.max(8, Math.min(at.top + (u.cursor.top ?? 0) - window.offsetHeight / 2, innerHeight - window.offsetHeight - 8))}px`;
  };
  return {
    cursor: { y: false, drag: { x: false, y: false }, points: { size: 8 } },
    plugins: [{ hooks: {
      init: () => { window = document.createElement("div"); window.className = "details"; window.hidden = true; document.body.append(window); },
      setCursor: show,
      setData: show, // the values go on while the mouse rests
      destroy: () => window?.remove(),
    } }],
  };
}
