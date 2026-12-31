// The conversation with the manager of a project. Orders to workers appear as
// cards in it, with everything that happened on the way.
import { useEffect, useRef, useState } from "react";
import { api, attempt } from "../lib/api";
import { Icon } from "../lib/icons";
import { Markdown } from "../lib/markdown";
import { server } from "../lib/server";
import { useNumber, useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { sends } from "../lib/wide";
import { itemsOf, useTalk, type Entry, type Item, type Question } from "../lib/talk";
import { submit } from "./parts";
import type { Roles } from "./ProjectRoles";

const speedOf = (brain: string | undefined) => (s: ReturnType<typeof server.get>) => s.state?.loaded.find((l) => `model:${l.modelId}` === brain)?.tokensPerSecond ?? null;

/** A model that writes a long file says nothing for minutes, so the page shows that it is still at it. */
function Busy({ brain }: { brain?: string }) {
  const t = useText();
  const n = useNumber();
  const [seconds, setSeconds] = useState(0);
  const speed = useStore(server, speedOf(brain));
  useEffect(() => { const id = setInterval(() => setSeconds((s) => s + 1), 1000); return () => clearInterval(id); }, []);
  return <p className="busy"><i className="dot" data-tone="work" />{t("agent.busy", { s: seconds })}{speed !== null && `, ${t("talk.speed", { v: n(speed, 1) })}`}</p>;
}

function Did({ entry }: { entry: Entry }) {
  const t = useText();
  const name = String(entry.data.name);
  const label = t(`tool.${name}`);
  return <p className="did"><span>{label === `tool.${name}` ? name : label}</span> {entry.data.input ? <code>{String(entry.data.input)}</code> : null}</p>;
}

function Ask({ project, ask, running }: { project: string; ask: Question; running: boolean }) {
  const t = useText();
  const { action, target } = ask.entry.data;
  const say = (allow: boolean) => void attempt(api("POST", `projects/${project}/answer`, { ask: ask.entry.data.ask, allow }));
  const answer = ask.answer?.data;
  return (
    <div className="ask" data-open={!answer && running}>
      <p><b>{t(`agent.ask.${String(action)}`)}</b> <code>{String(target)}</code></p>
      {answer || !running ? <p className="muted">{t(answer?.allow ? "agent.allowed" : answer?.late || !answer ? "talk.late" : "agent.denied")}</p> : <>
        <p className="muted">{t("talk.once")}</p>
        <div className="actions"><button className="accent" onClick={() => say(true)}>{t("agent.allow")}</button><button onClick={() => say(false)}>{t("agent.deny")}</button></div>
      </>}
    </div>
  );
}

function OrderCard({ item, project, running }: { item: Extract<Item, { type: "order" }>; project: string; running: boolean }) {
  const t = useText();
  const d = item.order.data;
  const texts = item.steps.filter((s) => s.kind === "text" && s.data.role === "worker");
  const report = item.result && texts.at(-1);
  const state = item.result ? (["done", "unchecked", "rejected"].includes(String(item.result.data.state)) ? String(item.result.data.state) : "open") : running ? "work" : "open";
  const steps = item.steps.filter((s) => s.kind === "tool").length;
  const line = (label: string, value: unknown) => value ? <><dt>{t(label)}</dt><dd>{String(value)}</dd></> : null;
  const check = item.check?.data;
  return (
    <article className="order" data-state={state}>
      <header><b>{t("talk.order", { n: Number(d.order), title: String(d.title) })}</b><span className="chip">{state === "work" ? t("talk.step", { n: Math.max(steps, 1) }) : t(`talk.${state}`)}</span></header>
      <dl>
        {line("talk.goal", d.goal)}{line("talk.why", d.why)}{line("talk.leave", d.leave)}{line("talk.finished", d.done)}
        {line("roles.worker", d.by)}
        {check && <><dt>{t("roles.reviewer")}</dt><dd data-check={String(check.state)}>{t(`talk.check.${String(check.state)}`)}{check.by ? `, ${check.by}` : ""}</dd></>}
      </dl>
      {item.asks.map((a) => <Ask key={a.entry.id} project={project} ask={a} running={running} />)}
      {item.steps.length > 0 && <details><summary>{t("talk.details", { n: steps })}</summary><div className="steps">
        {item.steps.map((s) => s.kind === "tool" ? <Did key={s.id} entry={s} /> : s.kind === "remind" ? <p key={s.id} className="muted">{t(s.data.role === "reviewer" ? "talk.remindCheck" : "talk.remind")}</p> : s !== report && s.data.text ? <Markdown key={s.id} text={s.data.text} /> : null)}
      </div></details>}
      {report?.data.text && <details><summary>{t("talk.report")}</summary><div className="steps"><Markdown text={report.data.text} /></div></details>}
      {check?.text && <details open={check.state === "failed"}><summary>{t("talk.verdict")}</summary><div className="steps"><Markdown text={check.text} /></div></details>}
      {item.result?.data.error && item.result.data.error !== "stopped" && <p className="problem">{t(`error.${item.result.data.error}`)}</p>}
    </article>
  );
}

function Said({ entry, before }: { entry: Entry; before?: Entry }) {
  const t = useText();
  const d = entry.data;
  const name = before?.kind === "text" || before?.kind === "tool" ? null : <h3>{t("talk.manager", { name: d.by ?? "" })}</h3>;
  switch (entry.kind) {
    case "user": return <div className="mine">{d.to === "worker" && <small>{t("talk.toWorker")}</small>}<p>{d.text}</p></div>;
    case "text": return <div className="theirs">{name}<Markdown text={d.text ?? ""} /></div>;
    case "tool": return <div className="theirs">{name}<Did entry={entry} /></div>;
    case "assign": return <p className="muted">{t("talk.assigned", { role: t(`roles.${String(d.to)}`), name: String(d.name || t("roles.nobody")) })}</p>;
    case "ask_probe": return <p className="muted">{t("talk.probing")}</p>;
    case "probe": return <article className="order" data-state="done"><header><b>{t("talk.probe")}</b><span className="muted">{d.by}</span></header><p className="muted">{t("talk.probeHint")}</p><Markdown text={d.text ?? ""} /></article>;
    case "cut": return <p className="cut">{t("talk.fresh")}</p>;
    case "end": return d.error ? <p className="problem">{t(`error.${d.error}`)}</p> : null;
  }
  return null;
}

export function ProjectTalk({ project, external, roles, onChange }: { project: string; external: boolean; roles: Roles; onChange: () => void }) {
  const t = useText();
  const { entries, run, ready } = useTalk(project, onChange);
  const [all, setAll] = useState(false);
  const end = useRef<HTMLDivElement>(null);
  const items = itemsOf(entries, all);
  const last = entries.at(-1);
  const waiting = entries.some((e) => e.kind === "ask" && !entries.some((a) => a.kind === "answer" && a.data.ask === e.data.ask));
  // A role can be changed in the conversation, then the choices are new.
  const assigned = entries.filter((e) => e.kind === "assign").length;
  useEffect(() => { if (assigned) roles.reload(); }, [assigned]); // eslint-disable-line
  useEffect(() => { end.current?.scrollIntoView({ block: "nearest" }); }, [entries.length, run]);
  // An order that a restart has cut off is over, although another one runs.
  const lastOrder = items.findLast((i) => i.type === "order");
  const send = async (text: string, to: string, form: HTMLFormElement) => {
    if (await attempt(api("POST", `projects/${project}/talk`, { text, to }))) form.reset();
  };
  const older = !all && entries.some((e) => e.kind === "cut");
  return (
    <section className="panel talkto">
      <header><h2>{t("talk.title")}</h2>
        {run ? <button className="quiet" onClick={() => void attempt(api("POST", `projects/${project}/stop`))}><Icon name="stop" />{t("chat.stop")}</button>
          : items.length > 0 && <button className="quiet" onClick={() => void attempt(api("POST", `projects/${project}/fresh`))}><Icon name="plus" />{t("talk.new")}</button>}
      </header>
      <div className="run-list">
        {older && <button className="quiet" onClick={() => setAll(true)}><Icon name="logs" />{t("talk.older")}</button>}
        {ready && items.length === 0 && <p className="muted">{t("talk.hint")}</p>}
        <ol className="said" aria-live="polite">{items.map((item, i) => {
          const before = items[i - 1];
          return <li key={item.type === "entry" ? item.entry.id : item.type === "ask" ? item.ask.entry.id : item.order.id}>
            {item.type === "order" ? <OrderCard item={item} project={project} running={run !== "" && item === lastOrder} />
              : item.type === "ask" ? <Ask project={project} ask={item.ask} running={run !== ""} />
                : <Said entry={item.entry} before={before?.type === "entry" ? before.entry : undefined} />}
          </li>;
        })}</ol>
        {run && !waiting && <Busy key={entries.length} brain={last?.data.brain ?? roles.brainOf("manager")} />}
        <div ref={end} />
      </div>
      {!roles.ready ? null : roles.brainOf("manager") || roles.brainOf("worker") ? (
        <form className="give" onSubmit={submit((v, form) => { if (v.text!.trim() && !run) void send(v.text!.trim(), v.to!, form); })}>
          <textarea name="text" rows={3} aria-label={t("talk.placeholder")} placeholder={t("talk.placeholder")} onKeyDown={(e) => { if (sends(e)) { e.preventDefault(); e.currentTarget.form!.requestSubmit(); } }} />
          <div className="row">
            <select name="to" aria-label={t("talk.to")}><option value="manager">{t("talk.toManager")}</option><option value="worker">{t("talk.toWorker")}</option></select>
            <button className="accent" disabled={run !== ""}><Icon name="send" />{t("talk.send")}</button>
          </div>
        </form>
      ) : <p className="muted">{t(external ? "agent.noBrain" : "agent.noLocal")}</p>}
    </section>
  );
}
