// A dock with panels for large screens. Panels can be moved, split and closed;
// the arrangement is remembered in this browser.
import { DockviewReact, type DockviewReadyEvent } from "dockview-react";
import "dockview-react/dist/styles/dockview.css";
import { useEffect, useRef, useState } from "react";
import { useStore } from "../lib/store";
import { settings, useLayoutName, view, type LayoutName } from "../lib/settings";
import { MachinePanel } from "../machine/MachinePanel";
import HistoryPanel from "../panels/HistoryPanel";
import RatesPanel from "../panels/RatesPanel";
import { dock, restore, save, titleOf } from "./layout";

const components = {
  machine: () => <MachinePanel />,
  rates: () => <RatesPanel />,
  history: () => <HistoryPanel />,
};
const theme = { name: "app", className: "dockview-theme-abyss dock", gap: 10 };

export default function Workspace() {
  const layout = useLayoutName();
  return <Layout key={layout} layout={layout} />;
}

function Layout({ layout }: { layout: LayoutName }) {
  // A hidden dock has zero height. Wait for the first visit before sizing its panels.
  const visible = useStore(view, (v) => v.page === "overview");
  const [opened, setOpened] = useState(visible);
  const timer = useRef(0);
  useEffect(() => { if (visible) setOpened(true); }, [visible]);
  useEffect(() => () => {
    clearTimeout(timer.current);
    dock.api = undefined;
  }, []);
  useEffect(() => settings.subscribe(() => dock.api?.panels.forEach((p) => p.api.setTitle(titleOf(p.id)))), []);
  const ready = ({ api }: DockviewReadyEvent) => {
    restore(api, layout);
    api.onDidLayoutChange(() => { clearTimeout(timer.current); timer.current = window.setTimeout(() => save(api, layout), 400); });
  };
  if (!opened) return null;
  return <DockviewReact components={components} onReady={ready} theme={theme} />;
}
