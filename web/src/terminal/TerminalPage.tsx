// The terminals: one window that fills the page, and up to three more beside it.
// Closing the page ends nothing. What runs is shown again on the next visit.
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { api, attempt, useResource } from "../lib/api";
import { Icon } from "../lib/icons";
import { server } from "../lib/server";
import { useText } from "../lib/settings";
import { createStore, useStore } from "../lib/store";
import { useWide } from "../lib/wide";
import { Confirm, Status } from "../pages/parts";
import { PracticeTerminal } from "./PracticeTerminal";
import { RealTerminal } from "./RealTerminal";

interface Session { id: string; name: string; alive: boolean; system: boolean }

const most = 4;
const place = "terminals-shown";
const remembered = (): string[] | null => { try { const v: unknown = JSON.parse(localStorage.getItem(place) ?? "null"); return Array.isArray(v) ? v.map(String) : null; } catch { return null; } };

/** Counts up when another part of the page wants a new terminal. */
export const wanted = createStore({ n: 0 });

function Frame({ title, note, big, children, onEnd, onHide, onBig, more }: { title: string; note?: string; big: boolean; children: ReactNode; onEnd?: () => void; onHide?: () => void; onBig?: () => void; more?: ReactNode }) {
  const t = useText();
  const dot = (kind: string, label: string, run?: () => void) => run ? <button className="light" data-kind={kind} title={label} aria-label={label} onClick={run} /> : <i className="light" data-kind={kind} />;
  return (
    <section className="window" data-big={big}>
      <header onDoubleClick={onBig}>
        <span className="lights">{dot("big", t(big ? "terminal.small" : "terminal.big"), onBig)}{dot("hide", t("terminal.hide"), onHide)}{dot("end", t("terminal.end"), onEnd)}</span>
        <b>{title}</b>
        <span className="side">{note && <span>{note}</span>}{more}</span>
      </header>
      {children}
    </section>
  );
}

/** The plus: what kind of terminal, or one that is running out of sight. */
function More({ system, hidden, onNew, onShow }: { system: string; hidden: Session[]; onNew: (system: boolean) => void; onShow: (id: string) => void }) {
  const t = useText();
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (!open) return;
    const away = (e: Event) => { if (e instanceof KeyboardEvent ? e.key === "Escape" : !box.current?.contains(e.target as Node)) setOpen(false); };
    document.addEventListener("pointerdown", away);
    document.addEventListener("keydown", away);
    return () => { document.removeEventListener("pointerdown", away); document.removeEventListener("keydown", away); };
  }, [open]);
  const pick = (run: () => void) => () => { setOpen(false); run(); };
  const single = !system && hidden.length === 0;
  return (
    <span className="more" ref={box}>
      <button className="add" aria-label={t("terminal.new")} title={t("terminal.new")} aria-expanded={single ? undefined : open} onClick={() => (single ? onNew(false) : setOpen(!open))}><Icon name="plus" /></button>
      {open && <span className="choice">
        {system && <button onClick={pick(() => onNew(true))}>{t("terminal.system", { name: system })}</button>}
        <button onClick={pick(() => onNew(false))}>{t(system ? "terminal.projects" : "terminal.new")}</button>
        {hidden.length > 0 && <small>{t("terminal.hidden")}</small>}
        {hidden.map((s) => <button key={s.id} onClick={pick(() => onShow(s.id))}>{s.name}</button>)}
      </span>}
    </span>
  );
}

export default function TerminalPage() {
  const t = useText();
  const me = useStore(server, (s) => s.info?.user);
  const allowed = me?.terminal ?? true;
  const system = (me?.role === "admin" && me.system) || "";
  const sessions = useResource<Session[]>(allowed ? "terminals" : null);
  const [shown, setShown] = useState<string[] | null>(remembered);
  const [big, setBig] = useState("");
  const wide = useWide(); // a phone shows one at a time
  const [titles, setTitles] = useState<Record<string, string>>({});
  const [ending, setEnding] = useState<Session>();
  const busy = useRef(false);
  const alive = sessions.data?.filter((s) => s.alive);
  const list = alive && (shown ?? alive.map((s) => s.id)).flatMap((id) => alive.find((s) => s.id === id) ?? []).slice(0, most);

  const show = useCallback((ids: string[]) => { localStorage.setItem(place, JSON.stringify(ids)); setShown(ids); }, []);
  const open = useCallback(async (asSystem: boolean, before: string[], names: string[]) => {
    if (busy.current || before.length >= most) return;
    busy.current = true;
    let n = 1;
    while (names.includes(t("panel.terminal", { n }))) n++;
    const made = await attempt(api<{ id: string }>("POST", "terminals", { name: t("panel.terminal", { n }), color: "", cols: 100, rows: 30, system: asSystem }));
    if (made) { show([...before, made.id]); setBig(wide ? "" : made.id); sessions.reload(); }
    busy.current = false;
  }, [show, sessions.reload, t, wide]);

  // Like a terminal program: the page opens with one that is ready to type in.
  const empty = list?.length === 0;
  const started = useRef(false);
  useEffect(() => {
    if (!empty || started.current || !alive) return;
    started.current = true;
    if (alive.length) show(alive.slice(0, most).map((s) => s.id)); else void open(system !== "", [], []);
  }, [empty]); // eslint-disable-line
  const n = useStore(wanted, (w) => w.n);
  const seen = useRef(n);
  useEffect(() => { if (n !== seen.current && list && alive) { seen.current = n; void open(system !== "", list.map((s) => s.id), alive.map((s) => s.name)); } }, [n, list]); // eslint-disable-line

  if (!allowed) return <div className="empty"><h2>{t("terminal.forbidden")}</h2><p>{t("terminal.forbiddenHint")}</p></div>;
  if (sessions.missing) return <div className="windows" data-count={1}><Frame title={t("terminal.notConnected")} big={false}><PracticeTerminal id="1" /></Frame></div>;
  if (!list || !alive) return sessions.error ? <Status of={sessions} /> : null;
  const ids = list.map((s) => s.id);
  const names = alive.map((s) => s.name);
  const hidden = alive.filter((s) => !ids.includes(s.id));
  const one = ids.includes(big) ? big : wide ? "" : ids[0] ?? "";
  const drop = (id: string) => { show(ids.filter((x) => x !== id)); sessions.reload(); };
  const end = async (s: Session) => { if (await attempt(api("DELETE", `terminals/${s.id}`)) !== undefined) drop(s.id); };
  return (
    <div className="windows" data-count={one ? 1 : list.length}>
      {!wide && list.length > 1 && <div className="switch" role="group" aria-label={t("nav.terminal")}>{list.map((s) => <button key={s.id} aria-pressed={s.id === one} onClick={() => setBig(s.id)}>{s.name}</button>)}</div>}
      {list.map((s, i) => (
        <div key={s.id} className="cell" hidden={one !== "" && one !== s.id}>
          <Frame title={titles[s.id] || s.name} note={system ? t(s.system ? "terminal.isSystem" : "terminal.isProjects") : undefined} big={one === s.id}
            onEnd={() => setEnding(s)} onHide={() => drop(s.id)} onBig={wide && list.length > 1 ? () => setBig(one ? "" : s.id) : undefined}
            more={(one ? one === s.id : i === list.length - 1) && list.length < most && <More system={system} hidden={hidden} onNew={(sys) => void open(sys, ids, names)} onShow={(id) => { show([...ids, id]); setBig(wide ? "" : id); }} />}>
            <RealTerminal id={s.id} onTitle={(title) => setTitles((old) => ({ ...old, [s.id]: title }))} onOver={() => drop(s.id)} />
          </Frame>
        </div>
      ))}
      {list.length === 0 && <div className="empty"><h2>{t("terminal.none")}</h2><div className="actions">
        {system && <button className="accent" onClick={() => void open(true, [], names)}><Icon name="plus" />{t("terminal.system", { name: system })}</button>}
        <button className={system ? undefined : "accent"} onClick={() => void open(false, [], names)}><Icon name="plus" />{t(system ? "terminal.projects" : "terminal.new")}</button>
        {hidden.map((h) => <button key={h.id} onClick={() => show([h.id])}>{h.name}</button>)}
      </div></div>}
      {ending && <Confirm title={t("terminal.endTitle", { name: titles[ending.id] || ending.name })} text={t("terminal.endText")} yes={t("terminal.end")} onYes={() => void end(ending)} onClose={() => setEnding(undefined)} />}
    </div>
  );
}
