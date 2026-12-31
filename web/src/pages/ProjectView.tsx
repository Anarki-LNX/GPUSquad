// One project: its settings, the agent, and the file about it. The file has the
// same four texts everywhere, so that every agent can take over at once.
import { useEffect, useState } from "react";
import { api, attempt, useResource } from "../lib/api";
import { Icon } from "../lib/icons";
import { useNumber, useText } from "../lib/settings";
import { useWide } from "../lib/wide";
import { ProjectParts, tabOf, type Part } from "../mobile/ProjectParts";
import { Confirm, Status, useTime } from "./parts";
import { RolePicks, useRoles } from "./ProjectRoles";
import { ProjectTalk } from "./ProjectTalk";
import { TextView, type TextFile } from "./ProjectTexts";

export const states = ["aktiv", "läuft", "ruht"] as const;
/** The status as it stands in the file, as the end of a key for texts. */
export const stateKey: Record<string, string> = { aktiv: "active", läuft: "running", ruht: "resting" };
export interface Project { id: string; name: string; goal: string; status: string; short: string; long: boolean; updatedAt: number; external: boolean; runId: string; waiting: boolean }
interface Step { commit: string; at: number; who: string | null; by: string | null; summary: string; files: string[]; akte: boolean }

function Diff({ project, commit }: { project: string; commit: string }) {
  const diff = useResource<{ text: string }>(`projects/${project}/diff/${commit}`);
  if (!diff.data) return <Status of={diff} />;
  return <pre className="diff">{diff.data.text.split("\n").map((l, i) => <span key={i} data-line={/^(\+\+\+|---|diff |index )/.test(l) ? "head" : l.startsWith("@@") ? "place" : l[0] === "+" ? "add" : l[0] === "-" ? "del" : undefined}>{l}{"\n"}</span>)}</pre>;
}

function Akte({ project, path, locked }: { project: Project; path: string; locked: boolean }) {
  const t = useText();
  const file = useResource<TextFile>(`projects/${project.id}/text?path=${path}`);
  if (!file.data) return <Status of={file} />;
  return <>
    {path === "STAND.md" && project.long && <p className="warning">{t("projects.long")}</p>}
    <TextView file={file.data} save={`projects/${project.id}/text`} locked={locked} onDirty={file.reload} />
  </>;
}

function Timeline({ project }: { project: Project }) {
  const t = useText();
  const time = useTime();
  const steps = useResource<Step[]>(`projects/${project.id}/timeline`);
  const [open, setOpen] = useState("");
  const [undo, setUndo] = useState<Step>();
  return <>
    <Status of={steps} />
    <ol className="timeline">{steps.data?.map((s) => (
      <li key={s.commit} data-known={s.who !== null}>
        <button className="line" aria-expanded={open === s.commit} onClick={() => setOpen(open === s.commit ? "" : s.commit)}><b>{s.summary}</b><time>{time(s.at)}</time></button>
        <p className="muted">{t("projects.who", { who: s.who ?? t("unknown"), by: s.by ?? t("unknown") })}</p>
        <p className="muted">{s.files.join(", ")}</p>
        {open === s.commit && <><Diff project={project.id} commit={s.commit} />{!project.runId && <button onClick={() => setUndo(s)}><Icon name="undo" />{t("projects.undo")}</button>}</>}
      </li>
    ))}</ol>
    {undo && <Confirm title={t("projects.undoTitle")} text={t("projects.undoText", { name: undo.summary })} yes={t("projects.undo")} onYes={() => void attempt(api("POST", `projects/${project.id}/undo/${undo.commit}`)).then(steps.reload)} onClose={() => setUndo(undefined)} />}
  </>;
}

const canShow = (path: string) => /\.(html?|svg|png|jpe?g|gif|webp|avif)$/i.test(path);

/** A file as a browser shows it. The page inside is locked in by the server: it
 * has no login, no internet and only the files of its own project. */
function Preview({ project, path }: { project: string; path: string }) {
  const t = useText();
  const [address, setAddress] = useState("");
  const [round, setRound] = useState(0);
  const [big, setBig] = useState(false);
  const [narrow, setNarrow] = useState(false);
  useEffect(() => {
    let gone = false;
    void attempt(api<{ address: string }>("POST", `projects/${project}/preview`)).then((a) => { if (a && !gone) setAddress(a.address); });
    return () => { gone = true; };
  }, [project, round]);
  useEffect(() => {
    if (!big) return;
    const key = (e: KeyboardEvent) => { if (e.key === "Escape") setBig(false); };
    document.addEventListener("keydown", key);
    return () => document.removeEventListener("keydown", key);
  }, [big]);
  const inside = path.replace(/^Arbeit\//, "").split("/").map(encodeURIComponent).join("/");
  return (
    <div className="preview" data-big={big}>
      <div className="bar">
        <button className="quiet" onClick={() => setRound(round + 1)}><Icon name="restart" />{t("projects.again")}</button>
        <button className="quiet" aria-pressed={narrow} onClick={() => setNarrow(!narrow)}>{t("projects.narrow")}</button>
        <button className="quiet" aria-pressed={big} onClick={() => setBig(!big)}>{t(big ? "projects.smaller" : "projects.bigger")}</button>
      </div>
      <div className="frame" data-narrow={narrow}>{address && <iframe key={address} title={path} src={address + inside} sandbox="allow-scripts allow-forms" referrerPolicy="no-referrer" />}</div>
      <p className="muted">{t("projects.previewHint")}</p>
    </div>
  );
}

function Files({ project }: { project: Project }) {
  const t = useText();
  const n = useNumber();
  const [path, setPath] = useState("Arbeit");
  const [open, setOpen] = useState("");
  const [source, setSource] = useState(false);
  const files = useResource<{ name: string; dir: boolean; size: number }[]>(`projects/${project.id}/files?path=${encodeURIComponent(path)}`);
  const text = useResource<TextFile>(open && (source || !canShow(open)) ? `projects/${project.id}/text?path=${encodeURIComponent(open)}` : null);
  const load = (p: string) => <a className="button quiet" href={`/api/v1/projects/${project.id}/download?path=${encodeURIComponent(p)}`} download><Icon name="load" />{t("projects.download")}</a>;
  if (open) return <>
    <div className="crumbs"><button className="quiet" onClick={() => setOpen("")}><Icon name="undo" />{open}</button><span className="actions">{canShow(open) && <span className="switch">{[false, true].map((s) => <button key={String(s)} aria-pressed={source === s} onClick={() => setSource(s)}>{t(s ? "projects.source" : "projects.preview")}</button>)}</span>}{load(open)}</span></div>
    {canShow(open) && !source ? <Preview project={project.id} path={open} /> : text.data ? <TextView file={text.data} plain save={`projects/${project.id}/text`} locked={project.runId !== ""} onDirty={text.reload} /> : text.error ? <p className="muted">{t("projects.noText")}</p> : null}
  </>;
  return <>
    {path !== "Arbeit" && <div className="crumbs"><button className="quiet" onClick={() => setPath(path.split("/").slice(0, -1).join("/"))}><Icon name="undo" />{path}</button></div>}
    <Status of={files} />
    {files.data?.length === 0 && <p className="muted">{t("projects.noFiles")}</p>}
    <ul className="tree">{files.data?.map((f) => <li key={f.name}>{f.dir
      ? <button className="quiet" onClick={() => setPath(`${path}/${f.name}`)}><Icon name="folder" />{f.name}</button>
      : <button className="quiet" onClick={() => { setSource(false); setOpen(`${path}/${f.name}`); }}><Icon name="file" />{f.name}<small>{n(Math.max(f.size / 1024, 0.1), 1)} kB</small></button>}</li>)}</ul>
  </>;
}

const tabs = ["preview", "stand", "decisions", "timeline", "files", "about"] as const;

export function ProjectView({ project, reload }: { project: Project; reload: () => void }) {
  const t = useText();
  const [chosen, setTab] = useState<(typeof tabs)[number]>();
  // A project that is a web page shows it first.
  const files = useResource<{ name: string; dir: boolean }[]>(`projects/${project.id}/files?path=Arbeit`);
  const page = files.data?.some((f) => f.name === "index.html" && !f.dir) ?? false;
  const [part, setPart] = useState<Part>("talk"); // what a phone shows
  const wide = useWide();
  const wanted = chosen && (chosen !== "preview" || page) ? chosen : page ? "preview" : "stand";
  const tab = wide ? wanted : tabOf(part, wanted);
  const [round, setRound] = useState(0);
  const fresh = () => { reload(); files.reload(); setRound((r) => r + 1); };
  const change = (part: object) => void attempt(api("PATCH", `projects/${project.id}`, part)).then(fresh);
  const busy = project.runId !== "";
  const roles = useRoles(project.id, project.external);
  return (
    <div className="desk" data-part={wide ? undefined : part}>
      {!wide && <ProjectParts part={part} page={page} onPick={setPart} />}
      <header>
        <div><h1>{project.name}</h1><p className="muted">{project.goal}</p></div>
        <label className="pick"><span>{t("projects.status")}</span><select value={project.status} disabled={busy} onChange={(e) => change({ status: e.target.value })}>{states.map((s) => <option key={s} value={s}>{t(`projects.${stateKey[s]}`)}</option>)}</select></label>
        <button disabled={busy} title={t("talk.probeWhy")} onClick={() => void attempt(api("POST", `projects/${project.id}/probe`))}><Icon name="restart" />{t("talk.probe")}</button>
      </header>
      <RolePicks project={project.id} external={project.external} roles={roles}>
        <label className="pick"><span>{t("projects.readers")}</span><select value={project.external ? "all" : "local"} disabled={busy} onChange={(e) => change({ external: e.target.value === "all" })}><option value="local">{t("projects.localOnly")}</option><option value="all">{t("projects.external")}</option></select><small>{t(project.external ? "roles.leaves" : "roles.stays")}</small></label>
      </RolePicks>
      <div className="halves">
        <ProjectTalk project={project.id} external={project.external} roles={roles} onChange={fresh} />
        <section className="panel akte">
          <div className="switch" role="tablist">{tabs.filter((id) => (wide ? id !== "preview" || page : tabOf("file", id) === id)).map((id) => <button key={id} role="tab" aria-selected={tab === id} aria-pressed={tab === id} onClick={() => setTab(id)}>{t(`projects.tab.${id}`)}</button>)}</div>
          <div className="sheet-body" key={`${tab}${round}`}>
            {tab === "preview" && <Preview project={project.id} path="Arbeit/index.html" />}
            {files.data && tab === "stand" && <Akte project={project} path="STAND.md" locked={busy} />}
            {tab === "decisions" && <Akte project={project} path="ENTSCHEIDUNGEN.md" locked={busy} />}
            {tab === "timeline" && <Timeline project={project} />}
            {tab === "files" && <Files project={project} />}
            {tab === "about" && <Akte project={project} path="START.md" locked={busy} />}
          </div>
        </section>
      </div>
    </div>
  );
}
