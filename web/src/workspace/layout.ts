// The dock of the overview. This file knows which panels exist and how the
// ready-made arrangements place them.
import type { DockviewApi } from "dockview-react";
import { type LayoutName, settings, translate, view } from "../lib/settings";

export type Preset = "standard" | "watch";
export const presets: Preset[] = ["standard", "watch"];
export const dock: { api?: DockviewApi } = {};
const storage = (layout: LayoutName) => layout === "classic" ? "dock-overview-2" : `dock-${layout}-1`;
let pending: Preset | undefined;

/** Title of a panel in the current language. */
export const titleOf = (id: string) => translate(settings.get().lang, `panel.${id}`);

function arrange(api: DockviewApi, preset: Preset): void {
  api.clear();
  const add = (id: string, reference?: string, direction?: "right" | "below" | "within", size?: { initialWidth?: number; initialHeight?: number }) =>
    api.addPanel({ id, component: id, title: titleOf(id), ...size, ...(reference && direction ? { position: { referencePanel: reference, direction } } : {}) });
  add("machine");
  add("rates", "machine", "below", { initialHeight: Math.max(220, api.height * 0.3) });
  if (preset === "watch") add("history", "machine", "right", { initialWidth: api.width * 0.32 });
  else { add("history", "rates", "within"); api.getPanel("rates")?.api.setActive(); }
}

/** Shows the overview in a ready-made arrangement. */
export function applyPreset(preset: Preset): void {
  view.set({ page: "overview" });
  if (dock.api) arrange(dock.api, preset);
  else pending = preset;
}

/** Restores the arrangement of the last visit, or the standard one. */
export function restore(api: DockviewApi, layout: LayoutName): void {
  dock.api = api;
  if (pending) {
    arrange(api, pending);
    pending = undefined;
    return;
  }
  try {
    const saved = localStorage.getItem(storage(layout));
    if (saved) { api.fromJSON(JSON.parse(saved)); return; }
  } catch {
    localStorage.removeItem(storage(layout)); // damaged or from an older version
  }
  arrange(api, "standard");
}

export const save = (api: DockviewApi, layout: LayoutName) => localStorage.setItem(storage(layout), JSON.stringify(api.toJSON()));
