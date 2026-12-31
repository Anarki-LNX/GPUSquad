// Functions that can be switched off. Everybody sees what is there, only admins
// change it. Before work gets lost, the page asks.
import { useState } from "react";
import { api, ApiError, attempt, useResource } from "../lib/api";
import { Icon } from "../lib/icons";
import { server } from "../lib/server";
import { settings, useNumber, useText, view, type Lang } from "../lib/settings";
import { useStore } from "../lib/store";
import { Confirm, Section, Status } from "./parts";

export interface Module {
  id: string; version: string; license: string; name: Record<Lang, string>; short: Record<Lang, string>; data: Record<Lang, string>;
  page: string; uses: string[]; diskMiB: number; ramMiB: number | null; vramMiB: number | null; on: boolean; ready: boolean | null;
  /** Programs and models of others that belong to it. Older servers do not say it. */
  parts?: { text: Record<Lang, string>; license: string; source: string }[];
}

export function ModulePanel({ of: m, admin, busy, onTurn }: { of: Module; admin: boolean; busy: boolean; onTurn: (on: boolean) => void }) {
  const t = useText();
  const n = useNumber();
  const lang = useStore(settings, (s) => s.lang);
  const memory = (miB: number | null) => (miB === null ? t("modules.unmeasured") : t("modules.gb", { n: n(miB / 1024, miB % 1024 ? 1 : 0) }));
  return (
    <Section title={m.name[lang]} text={m.short[lang]} action={admin && (
      <div className="switch" role="radiogroup" aria-label={m.name[lang]} aria-busy={busy}>
        {[true, false].map((on) => <button key={String(on)} role="radio" aria-checked={m.on === on} aria-pressed={m.on === on} disabled={busy} onClick={() => { if (m.on !== on) onTurn(on); }}>{t(on ? "modules.on" : "modules.off")}</button>)}
      </div>)}>
      {busy && <p className="muted" role="status">{t("modules.wait")}</p>}
      {m.ready === false && <p className="warning">{t("modules.notReady")}{admin && !!m.parts?.length && <> {t("modules.setUp")} <code>kiserver modul sammeln {m.id} ORDNER</code> <code>sudo kiserver modul einrichten {m.id} ORDNER</code></>}</p>}
      <dl className="facts">
        <div><dt>{t("modules.disk")}</dt><dd>{memory(m.diskMiB)}</dd></div>
        <div><dt>{t("modules.vram")}</dt><dd>{memory(m.vramMiB)}</dd></div>
        <div><dt>{t("modules.ram")}</dt><dd>{memory(m.ramMiB)}</dd></div>
      </dl>
      <ul className="hints">
        {m.uses.map((u) => <li key={u}>{t(`modules.use.${u}`)}</li>)}
        <li>{m.data[lang]}</li>
      </ul>
      <details><summary>{t("modules.details")}</summary><p>{t("modules.about", { version: m.version, license: m.license, id: m.id })}</p>
        {!!m.parts?.length && <><p>{t("modules.parts")}</p><ul className="hints">{m.parts.map((p) => <li key={p.source}>{p.text[lang]}, {t("modules.license", { license: p.license })}, <a href={p.source} target="_blank" rel="noreferrer">{new URL(p.source).host}</a></li>)}</ul></>}
      </details>
    </Section>
  );
}

export default function ModulesPage() {
  const t = useText();
  const lang = useStore(settings, (s) => s.lang);
  const admin = useStore(server, (s) => s.info?.user?.role === "admin");
  const modules = useResource<Module[]>("modules");
  const [busy, setBusy] = useState("");
  const [ask, setAsk] = useState<Module>();
  const turn = async (m: Module, on: boolean, confirm = false) => {
    setBusy(m.id);
    try {
      await api("PUT", `modules/${m.id}`, { on, confirm });
    } catch (e) {
      if (e instanceof ApiError && e.key === "needs_confirm") setAsk(m);
      else await attempt(Promise.reject(e));
    }
    setBusy("");
    modules.reload();
  };
  return (
    <><section className="page modules">
      <div className="title"><h1>{t("nav.modules")}</h1><button className="quiet" onClick={() => view.set({ page: "settings" })}><Icon name="settings" />{t("nav.settings")}</button></div>
      <p className="muted">{t(admin ? "modules.text" : "modules.textUser")}</p>
      {modules.data?.map((m) => <ModulePanel key={m.id} of={m} admin={admin} busy={busy === m.id} onTurn={(on) => void turn(m, on)} />)}
      {modules.data?.length === 0 && <div className="empty"><p>{t("modules.none")}</p></div>}
      <Status of={modules} />
    </section>
    {ask && <Confirm title={t("modules.ask", { name: ask.name[lang] })} text={t(`modules.busy.${ask.id}`)} yes={t("modules.turnOff")} onYes={() => void turn(ask, false, true)} onClose={() => setAsk(undefined)} />}</>
  );
}
