// A team in a conversation: who belongs to it, and what every member has said.
import { useState } from "react";
import { Markdown } from "../lib/markdown";
import { server } from "../lib/server";
import { useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { chooseTeam, elsewhere } from "./choose";

export interface Part { modelId: string; name: string; text: string; error: string; detail?: string; done?: boolean }
export interface Choice { id: string; name: string }
export interface TeamChoice { lead: string; members: string[] }
export const MOST = 6;

/** The model id of a team, as the server reads it. */
export const teamId = (team: TeamChoice) => `team:${JSON.stringify([team.lead, ...team.members])}`;
export function readTeam(id: string): TeamChoice | undefined {
  if (!id.startsWith("team:")) return undefined;
  try {
    const [lead, ...members] = JSON.parse(id.slice(5)) as string[];
    return { lead: lead!, members };
  } catch {
    return undefined; // written by another version
  }
}

/** Remembers the last team in this browser. */
export function useTeam(given: TeamChoice | undefined, choices: Choice[]): [TeamChoice, (next: TeamChoice) => void] {
  const [last] = useState(() => readTeam(localStorage.getItem("team") ?? ""));
  const [own, setOwn] = useState<TeamChoice>();
  // The team of this conversation counts more than the last one of another.
  return [chooseTeam(own ?? given ?? last, choices), (next) => { localStorage.setItem("team", teamId(next)); setOwn(next); }];
}

const nameIn = (c: Choice) => (c.id.startsWith("chatgpt:") ? `${c.name} (ChatGPT)` : c.name);

/** Choice of the members and of the one that sums up. */
export function TeamPicker({ team, choices, onChange }: { team: TeamChoice; choices: Choice[]; onChange: (next: TeamChoice) => void }) {
  const t = useText();
  const toggle = (id: string, on: boolean) => {
    const members = on ? [...team.members, id] : team.members.filter((m) => m !== id);
    onChange({ members, lead: team.lead });
  };
  const leaves = [...team.members, team.lead].some(elsewhere);
  return (
    <div className="team">
      <fieldset aria-label={t("team.members")}>{choices.map((c) => { const on = team.members.includes(c.id); return <label key={c.id}><input type="checkbox" checked={on} disabled={!on && team.members.length >= MOST} onChange={(e) => toggle(c.id, e.target.checked)} />{nameIn(c)}</label>; })}</fieldset>
      <label className="lead">{t("team.lead")}<select value={team.lead} onChange={(e) => onChange({ ...team, lead: e.target.value })}>{!team.lead && <option value="" disabled>{t("chat.choose")}</option>}{choices.map((c) => <option key={c.id} value={c.id}>{nameIn(c)}</option>)}</select></label>
      <p className="muted">{team.members.length < 2 ? t("team.few") : t("team.hint", { n: team.members.length })} {leaves && t("team.leaves")}</p>
    </div>
  );
}

/** The answers of the members side by side, folded until somebody wants to read them. */
export function Parts({ parts, live }: { parts: Part[]; live: boolean }) {
  const t = useText();
  const [open, setOpen] = useState<number>();
  const shown = open === undefined ? undefined : parts[open];
  const known = useStore(server, (s) => s.state?.models);
  const nameOf = (p: Part) => known?.find((m) => m.id === p.modelId)?.name ?? p.name; // local ones are stored by their file
  return (
    <div className="parts">
      <div className="heads-of">{parts.map((p, i) => {
        const state = p.error ? "error" : live && !p.done ? "work" : "ready";
        return <button key={i} aria-expanded={i === open} data-state={state} onClick={() => setOpen(i === open ? undefined : i)}><b>{nameOf(p)}</b><em>{t(state === "error" ? "external.failed" : state === "work" ? (p.text ? "team.writes" : "external.works") : "team.done")}</em><span>{p.error ? t(`error.${p.error}`) : p.text.replace(/[#*_`>]/g, "").slice(0, 160)}</span></button>;
      })}</div>
      {shown && <div className="part"><h3>{nameOf(shown)}</h3>{shown.error && <p className="problem">{t(`error.${shown.error}`)}</p>}{shown.detail && <p className="muted">{t("chat.said", { text: shown.detail })}</p>}<Markdown text={shown.text} /></div>}
      <h3 className="common">{t(live ? "team.sums" : "team.common")}</h3>
    </div>
  );
}
