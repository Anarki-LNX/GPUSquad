// The library: installed models with measurements, and the search for new ones.
import { useState } from "react";
import { api, attempt, useResource } from "../lib/api";
import { Icon } from "../lib/icons";
import { server, unload } from "../lib/server";
import { useKept, useNumber, useText, view } from "../lib/settings";
import { useStore } from "../lib/store";
import type { Model, Verdict } from "../lib/types";
import { LoadButton, VerdictLine } from "../models/ModelParts";
import { External } from "./External";
import { usePainterText } from "../machine/Painter";
import { Confirm, JobList, Section, Status, submit, useTime } from "./parts";

interface Benchmark { modelId: string; at: number; readPerSecond: number; writePerSecond: number; cards: number }

function Files({ repo }: { repo: string }) {
  const t = useText();
  const n = useNumber();
  const models = useStore(server, (s) => s.state)!.models;
  const files = useResource<{ file: string; sizeMiB: number; tableMiB: number; verdict: Verdict; reason: string }[]>(`search/files?repo=${encodeURIComponent(repo)}`);
  if (!files.data) return files.error ? <Status of={files} /> : <p className="muted">{t("loading")}</p>;
  if (!files.data.length) return <p className="muted">{t("search.noFiles")}</p>;
  return (
    <ul className="files">{files.data.map((f) => (
      <li key={f.file}>
        <span className="name">{f.file}</span><b>{n(f.sizeMiB / 1024, 1)} GB</b>
        <span className="verdict" data-verdict={f.verdict}><b>{t(`verdict.${f.verdict}`)}</b> {t(`reason.${f.reason}`)}{f.tableMiB > 0 && ` ${t("search.table", { gb: n(f.tableMiB / 1024, 1) })}`}</span>
        {models.some((m) => m.installed && m.id === f.file) ? <b className="have">{t("search.have")}</b> : <button onClick={() => void attempt(api("POST", "downloads", { repo, file: f.file }))}><Icon name="load" />{t("search.download")}</button>}
      </li>
    ))}</ul>
  );
}

function Search() {
  const t = useText();
  const n = useNumber();
  const [query, setQuery] = useKept("models-query");
  const [open, setOpen] = useKept("models-open");
  const found = useResource<{ repo: string; downloads: number; license: string }[]>(query ? `search?q=${encodeURIComponent(query)}` : null);
  return (
    <Section title={t("search.title")} text={t("search.privacy")}>
      <form className="row" onSubmit={submit((v) => { setOpen(""); if (v.q === query) found.reload(); else setQuery(v.q!.trim()); })}>
        <input name="q" type="search" defaultValue={query} aria-label={t("search.title")} placeholder={t("search.placeholder")} /><button><Icon name="search" />{t("nav.search")}</button>
      </form>
      {query && !found.data && !found.error && <p className="muted">{t("loading")}</p>}
      <Status of={found} />
      {found.data?.length === 0 && <p className="muted">{t("search.nothing")}</p>}
      <ul className="results">{found.data?.map((r) => (
        <li key={r.repo}>
          <button className="line" aria-expanded={open === r.repo} onClick={() => setOpen(open === r.repo ? "" : r.repo)}><b>{r.repo}</b><span>{!r.license || r.license === "?" ? t("search.noLicense") : r.license}</span><span>{t("search.downloads", { n: n(r.downloads) })}</span></button>
          {open === r.repo && <Files repo={r.repo} />}
        </li>
      ))}</ul>
    </Section>
  );
}

export default function ModelsPage() {
  const t = useText();
  const [where, setWhere] = useState(() => localStorage.getItem("models-where") ?? "local");
  return (
    <div className="page">
      <header className="title"><h1>{t("nav.models")}</h1>
        <div className="switch" role="group" aria-label={t("models.where")}>{["local", "remote"].map((w) => <button key={w} aria-pressed={w === where} onClick={() => { setWhere(w); localStorage.setItem("models-where", w); }}>{t(`models.${w}`)}</button>)}</div>
      </header>
      {where === "local" ? <LocalModels /> : <External />}
    </div>
  );
}

function LocalModels() {
  const t = useText();
  const n = useNumber();
  const time = useTime();
  const state = useStore(server, (s) => s.state)!;
  /** Cards of other computers would help this model. */
  const far = (m: Model) => !m.here && state.machine.cards.some((c) => c.net);
  const benchmarks = useResource<Benchmark[]>("benchmarks");
  const [remove, setRemove] = useState<Model>();
  const busy = state.jobs.length > 0;
  const painterText = usePainterText(state);
  const admin = useStore(server, (s) => s.info?.user?.role === "admin");
  return (
    <>
      <JobList kinds={["download", "benchmark", "load"]} />
      <Section title={t("library.title")} text={t(state.models.some((m) => m.installed) ? "library.text" : "library.empty")}>
      <ul className="library local">{state.models.filter((m) => m.installed).map((m) => {
        const loaded = state.loaded.some((l) => l.modelId === m.id);
        const last = benchmarks.data?.filter((b) => b.modelId === m.id).sort((a, b) => b.at - a.at)[0];
        return (
          <li key={m.id} data-loaded={loaded}>
            <i className="comb" style={{ "--layers": m.layers } as React.CSSProperties} />
            <div><h2>{m.name}</h2><p className="muted">{m.quant}, {!m.license || m.license === "?" ? t("search.noLicense") : m.license}, {t("card.layers", { n: m.layers })}</p><VerdictLine model={m} state={state} />
              {admin && (m.here || state.machine.cards.some((c) => c.net)) && <div className="ahead" role="radiogroup" aria-label={t("here.title")} title={t("here.hint")}><span className="muted">{t("here.title")}</span><div className="switch">{[false, true].map((k) => <button key={String(k)} role="radio" aria-checked={k === (m.here ?? false)} aria-pressed={k === (m.here ?? false)} onClick={() => void attempt(api("PUT", `models/${encodeURIComponent(m.id)}/cards`, { here: k }))}>{t(k ? "here.only" : "here.all")}</button>)}</div>{loaded && <small className="muted">{t("ahead.next")}</small>}</div>}
              {m.canAhead && admin && <div className="ahead" role="radiogroup" aria-label={t("ahead.title")} title={t(far(m) ? "ahead.far" : "ahead.hint")}><span className="muted">{t("ahead.title")}</span><div className="switch">{[0, 1, 2].map((k) => <button key={k} role="radio" disabled={far(m)} aria-checked={k === (far(m) ? 0 : m.ahead ?? 0)} aria-pressed={k === (far(m) ? 0 : m.ahead ?? 0)} onClick={() => void attempt(api("PUT", `models/${encodeURIComponent(m.id)}/ahead`, { tokens: k }))}>{k || t("ahead.off")}</button>)}</div>{far(m) ? <small className="muted">{t("ahead.far")}</small> : loaded && <small className="muted">{t("ahead.next")}</small>}</div>}
            </div>
            <dl>
              <div><dt>{t("library.cards")}</dt><dd>{n(m.weightsMiB / 1024, 1)} GB</dd></div>
              <div><dt>{t("library.table")}</dt><dd className={m.tableMiB ? "" : "none"}>{m.tableMiB ? `${n(m.tableMiB / 1024, 1)} GB` : "–"}</dd></div>
              {last ? <><div title={time(last.at)}><dt>{t("library.write")}</dt><dd>{n(last.writePerSecond, 1)}</dd></div><div title={time(last.at)}><dt>{t("library.read")}</dt><dd>{n(last.readPerSecond)}</dd></div></> : <><div title={t("library.unmeasured")}><dt>{t("library.write")}</dt><dd className="none">–</dd></div><div title={t("library.unmeasured")}><dt>{t("library.read")}</dt><dd className="none">–</dd></div></>}
            </dl>
            <div className="actions">
              {loaded ? <button onClick={() => void unload(m.id)}><Icon name="eject" />{t("machine.unload")}</button> : <LoadButton model={m} state={state} />}
              <button className="quiet" disabled={busy || benchmarks.missing} title={benchmarks.missing ? t("missing.title") : undefined} onClick={() => void attempt(api("POST", `models/${encodeURIComponent(m.id)}/benchmark`)).then(benchmarks.reload)}><Icon name="speed" />{t("library.measure")}</button>
              {state.source === "real" && <button className="quiet" disabled={loaded} onClick={() => setRemove(m)}><Icon name="trash" />{t("delete")}</button>}
            </div>
          </li>
        );
      })}
        {state.painters.map((p) => (
          <li key={p.id} data-loaded={!!p.paint}>
            <i className="comb" style={{ "--layers": 16 } as React.CSSProperties} />
            <div><h2>{p.name}</h2><p className="muted">{t("painter.what")}</p><p className={p.paint ? "at-work" : ""}>{p.paint ? `${t("card.painting")}: ` : ""}{painterText(p)}</p></div>
            <dl><div><dt>{t("painter.needs")}</dt><dd>{p.needMiB ? `${n(p.needMiB / 1024, 1)} GB` : "–"}</dd></div></dl>
            <div className="actions"><button onClick={() => view.set({ page: "pictures" })}><Icon name="pictures" />{t("nav.pictures")}</button></div>
          </li>
        ))}</ul>
      </Section>
      <Search />
      {remove && <Confirm title={t("library.deleteTitle", { name: remove.name })} text={t("library.deleteText", { gb: n((remove.weightsMiB + remove.tableMiB) / 1024, 1) })} yes={t("library.deleteYes")} onYes={() => void attempt(api("DELETE", `models/${encodeURIComponent(remove.id)}`))} onClose={() => setRemove(undefined)} />}
    </>
  );
}
