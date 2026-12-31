// The frame around everything: login, menu, pages, messages, dialogs.
import { lazy, Suspense, useEffect, useRef, useState, type ComponentType } from "react";
import { Navigation } from "./nav/Navigation";
import { DragCable } from "./models/DragCable";
import { notice } from "./lib/api";
import { Boundary } from "./lib/Boundary";
import { confirmLoad, nameOf, pending, server } from "./lib/server";
import { settings, useText, view, type Page } from "./lib/settings";
import { useStore } from "./lib/store";
import { useWide } from "./lib/wide";

const Workspace = lazy(() => import("./workspace/Workspace"));
const TerminalPage = lazy(() => import("./terminal/TerminalPage"));
const PhoneFrame = lazy(() => import("./mobile/PhoneFrame"));
const PhoneOverview = lazy(() => import("./mobile/PhoneOverview"));
const CommandPalette = lazy(() => import("./command/CommandPalette"));
const LoginPage = lazy(() => import("./pages/LoginPage"));
const pagesOf: Partial<Record<Page, ComponentType>> = {
  models: lazy(() => import("./pages/ModelsPage")), chat: lazy(() => import("./pages/ChatPage")), voice: lazy(() => import("./pages/VoicePage")), pictures: lazy(() => import("./pages/PicturesPage")), projects: lazy(() => import("./pages/ProjectsPage")),
  sources: lazy(() => import("./pages/SourcesPage")), logs: lazy(() => import("./pages/LogsPage")), settings: lazy(() => import("./panels/SettingsPage")), modules: lazy(() => import("./pages/ModulesPage")),
};

function ConfirmDialog() {
  const t = useText();
  const plan = useStore(pending, (p) => p.plan);
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (plan) dialog.current?.showModal();
    else dialog.current?.close();
  }, [plan]);
  const state = server.get().state!;
  const names = plan?.displaces.map((id) => nameOf(state, id)).join(", ") ?? "";
  return (
    <dialog ref={dialog} onClose={() => pending.set({ plan: null })}>
      {plan && <>
        <h2>{t("confirm.title")}</h2>
        <p>{t("confirm.text", { name: nameOf(state, plan.modelId), names })}</p>
        <div className="actions">
          <button onClick={() => pending.set({ plan: null })}>{t("confirm.no")}</button>
          <button className="accent" onClick={() => { void confirmLoad(plan, true); pending.set({ plan: null }); }}>{t("confirm.yes", { names })}</button>
        </div>
      </>}
    </dialog>
  );
}

function Notice() {
  const t = useText();
  const { key, at } = useStore(notice, (n) => n);
  const away = useStore(server, (s) => s.state !== null && !s.online);
  // Browsers drop connections for a moment whenever a network changes. Only a longer gap is worth a word.
  const [lost, setLost] = useState(false);
  useEffect(() => {
    if (!away) { setLost(false); return; }
    const timer = setTimeout(() => setLost(true), 4000);
    return () => clearTimeout(timer);
  }, [away]);
  useEffect(() => {
    if (!key) return;
    const timer = setTimeout(() => notice.set({ key: "" }), 6000);
    return () => clearTimeout(timer);
  }, [key, at]);
  const text = lost ? t("offline") : key && t(key);
  return <div className="notice" role="status" hidden={!text}>{text}</div>;
}

/** The whole application. */
export function App() {
  const t = useText();
  const page = useStore(view, (v) => v.page);
  const palette = useStore(view, (v) => v.palette);
  const nav = useStore(settings, (s) => s.nav);
  const info = useStore(server, (s) => s.info);
  const ready = useStore(server, (s) => s.state !== null);
  const isWide = useWide();
  // Nobody stays on the page of a module that is switched off.
  const gone = useStore(server, (s) => s.info?.hidden?.includes(page) ?? false);
  useEffect(() => {
    if (!gone) return;
    view.set({ page: "overview" });
    notice.set({ key: "error.module_off", at: Date.now() });
  }, [gone]);
  // Terminals start when somebody opens them and then stay alive.
  const [terminals, setTerminals] = useState(false);
  if (page === "terminal" && !terminals) setTerminals(true);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        e.stopPropagation(); // the terminal must not receive it as well
        if (server.get().state) view.set({ palette: !view.get().palette });
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, []);
  if (info && (info.setupNeeded || info.user === null)) return <Suspense fallback={null}><LoginPage key={String(info.setupNeeded)} info={info} /><Notice /></Suspense>;
  const Current = gone ? undefined : pagesOf[page];
  return (
    <div className="app" data-nav={isWide ? nav : "bottom"}>
      {isWide ? <Navigation /> : <Suspense fallback={null}><PhoneFrame /></Suspense>}
      <main>
        {!ready ? <p className="connecting">{t("loadingUi")}</p> : (
          <Suspense fallback={null}>
            {/* Overview and terminals stay alive while another page is shown. */}
            {isWide ? <div className="workspace" hidden={page !== "overview"}><Boundary><Workspace /></Boundary></div> : page === "overview" && <Boundary><PhoneOverview /></Boundary>}
            {terminals && <div className="workspace" hidden={page !== "terminal"}><Boundary><TerminalPage /></Boundary></div>}
            {Current && <div className="sheet"><Boundary key={page}><Current /></Boundary></div>}
          </Suspense>
        )}
      </main>
      {ready && <><Suspense fallback={null}>{palette && <CommandPalette />}</Suspense><ConfirmDialog /><DragCable /></>}
      <Notice />
    </div>
  );
}
