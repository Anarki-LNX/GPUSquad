// The workspace: all projects with their state, who we work for and by which
// rules, and one page for each project. The texts are plain files on the server.
import { useEffect, useState } from "react";
import { api, attempt, useResource } from "../lib/api";
import { Icon } from "../lib/icons";
import { server } from "../lib/server";
import { useKept, useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { useWide } from "../lib/wide";
import { Drawer } from "../mobile/Drawer";
import { Field, Section, Status, submit, useTime } from "./parts";
import { RolePicks, useRoles } from "./ProjectRoles";
import { TextView, type TextFile } from "./ProjectTexts";
import { ProjectView, stateKey, states, type Project } from "./ProjectView";

const tone = (p: Project) => (p.waiting ? "wait" : p.runId ? "work" : p.status === "aktiv" ? "idle" : p.status === "läuft" ? "good" : "rest");
const kept = ["04_Geschaeftsfuehrung/TERMINE.md", "04_Geschaeftsfuehrung/STAND.md"];

function Overview({ projects, open }: { projects: Project[]; open: (id: string) => void }) {
  const t = useText();
  const time = useTime();
  const texts = useResource<TextFile[]>("workspace");
  const roles = useRoles("", true);
  return (
    <div className="desk">
      <header><div><h1>{t("projects.overview")}</h1><p className="muted">{t("projects.count", { n: projects.length, active: projects.filter((p) => p.status === "aktiv").length })}</p></div></header>
      <RolePicks project="" external roles={roles}><p className="muted">{t("roles.forAll")}</p></RolePicks>
      <div className="halves">
        <section className="panel"><header><h2>{t("nav.projects")}</h2></header>
          {projects.length === 0 && <p className="muted">{t("projects.none")}</p>}
          <ul className="rows plan">{projects.map((p) => (
            <li key={p.id}><i className="dot" data-tone={tone(p)} /><button className="quiet" onClick={() => open(p.id)}>{p.name}</button><span className="muted">{p.waiting ? t("projects.waits") : p.runId ? t("projects.working") : p.short}</span><span className="chip">{t(`projects.${stateKey[p.status] ?? "active"}`)}</span><time className="muted">{time(p.updatedAt)}</time></li>
          ))}</ul>
        </section>
        <div className="stack">{kept.map((path) => { const file = texts.data?.find((f) => f.path === path); return file && (
          <section key={path} className="panel"><header><h2>{t(path === kept[0] ? "projects.dates" : "projects.whole")}</h2></header><TextView file={file} save="workspace" onDirty={texts.reload} /></section>
        ); })}</div>
      </div>
    </div>
  );
}

function Texts() {
  const t = useText();
  const wide = useWide();
  const texts = useResource<TextFile[]>("workspace");
  const [path, setPath] = useState("01_Person/UEBER-MICH.md");
  const file = texts.data?.find((f) => f.path === path);
  const nameOf = (path: string) => path.split("/").at(-1)!.replace(".md", "");
  const titleOf = (f: TextFile) => (f.path.startsWith("06_Vorlagen/Projekt/") ? t("projects.template", { name: nameOf(f.path) }) : /^# (.+)$/m.exec(f.text)?.[1] ?? nameOf(f.path));
  // Folders have names without umlauts, so that every system can read them.
  const readable = (folder: string) => folder.replace(/^\d+_/, "").replace("Geschaeftsfuehrung", "Geschäftsführung");
  const shown = (texts.data ?? []).filter((f) => !kept.includes(f.path));
  const folderOf = (f: TextFile) => (f.path.includes("/") ? f.path.split("/")[0]! : "");
  const groups = [...new Set(shown.map(folderOf))].map((folder) => [folder, shown.filter((f) => folderOf(f) === folder)] as const);
  return (
    <div className="desk">
      <header><div><h1>{t("projects.texts")}</h1><p className="muted">{t("projects.textsHint")}</p></div></header>
      <Status of={texts} />
      <div className="halves texts">
        {!wide ? <select aria-label={t("projects.texts")} value={path} onChange={(e) => setPath(e.target.value)}>{groups.map(([folder, files]) => <optgroup key={folder} label={readable(folder)}>{files.map((f) => <option key={f.path} value={f.path}>{titleOf(f)}</option>)}</optgroup>)}</select> : <nav className="panel" aria-label={t("projects.texts")}>{groups.map(([folder, files]) => <div key={folder}>{folder && <h3>{readable(folder)}</h3>}<ul>{files.map((f) => <li key={f.path} aria-current={f.path === path ? "true" : undefined}><button className="quiet" onClick={() => setPath(f.path)}>{titleOf(f)}</button></li>)}</ul></div>)}</nav>}
        {file && <section className="panel"><header><h2>{titleOf(file)}</h2></header><div className="sheet-body"><TextView file={file} save="workspace" onDirty={texts.reload} /></div></section>}
      </div>
    </div>
  );
}

function New({ onMade }: { onMade: (id: string) => void }) {
  const t = useText();
  return (
    <div className="desk"><header><div><h1>{t("projects.new")}</h1><p className="muted">{t("projects.newHint")}</p></div></header>
      <section className="panel narrow"><form className="form" onSubmit={submit((v) => void attempt(api<{ id: string }>("POST", "projects", { name: v.name!.trim(), goal: v.goal!.trim() })).then((p) => { if (p) onMade(p.id); }))}>
        <Field label={t("user.name")}><input name="name" required maxLength={100} /></Field>
        <Field label={t("projects.goal")} hint={t("projects.goalHint")}><textarea name="goal" rows={3} /></Field>
        <button className="accent">{t("projects.create")}</button>
      </form></section>
    </div>
  );
}

export default function ProjectsPage() {
  const t = useText();
  const info = useStore(server, (s) => s.info);
  const projects = useResource<Project[]>("projects");
  const [open, setOpen] = useKept("project-open");
  // An agent can end while another page is open.
  const working = projects.data?.some((p) => p.runId);
  useEffect(() => { if (!working) return; const id = setInterval(projects.reload, 5000); return () => clearInterval(id); }, [working, projects.reload]);
  if (projects.error === "no_account" && info?.accounts && info.user?.role === "admin") return (
    <div className="page"><h1>{t("nav.projects")}</h1><Section title={t("projects.account")} text={t("projects.accountHint")} action={<button className="accent" onClick={() => void attempt(api("POST", `users/${info.user!.id}/account`)).then(projects.reload)}>{t("users.makeAccount")}</button>} /></div>
  );
  if (projects.error && !projects.data) return <div className="page"><h1>{t("nav.projects")}</h1><Status of={projects} /></div>;
  if (!projects.data) return null;
  const current = projects.data.find((p) => `p:${p.id}` === open);
  const place = current ? open : open === "new" || open === "texts" ? open : "all";
  const item = (id: string, label: string, dot: string, note = "") => <li key={id} aria-current={place === id ? "true" : undefined}><button className="quiet" onClick={() => setOpen(id)}><i className="dot" data-tone={dot} /><span>{label}</span>{note && <small>{note}</small>}</button></li>;
  return (
    <div className="split projects">
      <Drawer label={t("nav.projects")} title={current?.name ?? t(place === "new" ? "projects.new" : place === "texts" ? "projects.texts" : "projects.overview")}>
        <button onClick={() => setOpen("new")}><Icon name="plus" />{t("projects.new")}</button>
        <ul>{item("all", t("projects.overview"), "idle")}{item("texts", t("projects.texts"), "rest")}</ul>
        {states.map((s) => { const list = projects.data!.filter((p) => p.status === s).sort((a, b) => a.name.localeCompare(b.name)); return list.length > 0 && <div key={s}><h3>{t(`projects.${stateKey[s]}`)}</h3><ul>{list.map((p) => item(`p:${p.id}`, p.name, tone(p), p.waiting ? t("projects.waiting") : p.runId && t("projects.busy")))}</ul></div>; })}
      </Drawer>
      {place === "new" ? <New onMade={(id) => { projects.reload(); setOpen(`p:${id}`); }} /> : place === "texts" ? <Texts /> : current ? <ProjectView key={current.id} project={current} reload={projects.reload} /> : <Overview projects={projects.data} open={(id) => setOpen(`p:${id}`)} />}
    </div>
  );
}
