// Talking to the loaded models. Answers stream in, thinking stays folded away.
import { useEffect, useRef, useState } from "react";
import { api, ApiError, attempt, readEvents, useResource } from "../lib/api";
import { Icon } from "../lib/icons";
import { Markdown } from "../lib/markdown";
import { nameOf, server } from "../lib/server";
import { useKept, useNumber, useText, view } from "../lib/settings";
import { useStore } from "../lib/store";
import { sends } from "../lib/wide";
import { Drawer } from "../mobile/Drawer";
import { usagePage, usePlanModels } from "./ChatGPT";
import { choose, elsewhere } from "./choose";
import { chatWith, type Source } from "./Providers";
import { Steps, type Step } from "./Steps";
import { Parts, readTeam, TeamPicker, teamId, useTeam, type Part } from "./Team";
import { Confirm, Status, submit } from "./parts";

interface ChatHead { id: string; title: string; modelId: string; updatedAt: number }
interface Message { role: "user" | "assistant"; text: string; at: number; tokensPerSecond?: number | null; parts?: Part[]; model?: string; error?: string; detail?: string; steps?: Step[] }
interface Live { parts: Part[]; steps: Step[]; question: string; text: string; thinking: string; place: number | null; error: string; detail: string }

/** Why there is no answer, with the words of the provider. */
function Problem({ error, detail }: { error: string; detail?: string }) {
  const t = useText();
  return <div className="problem"><p>{t(`error.${error}`)}</p>{detail && <p className="muted">{t("chat.said", { text: detail })}</p>}</div>;
}

function Conversation({ id, first, onChange }: { id: string; first: string; onChange: () => void }) {
  const t = useText();
  const n = useNumber();
  const state = useStore(server, (s) => s.state)!;
  const chat = useResource<ChatHead & { messages: Message[]; answering: boolean }>(`chats/${id}`);
  const [live, setLive] = useState<Live>();
  const [model, setModel] = useState(first);
  const [web, setWeb] = useKept("chat-web");
  const abort = useRef<AbortController>(undefined);
  const end = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const follow = useRef(true);
  const sources = useResource<Source[]>("sources");
  const planModels = usePlanModels();
  const choices = [...state.loaded.map((l) => ({ id: l.modelId, name: nameOf(state, l.modelId) })), ...(sources.data ?? []).map((s) => ({ id: `source:${s.id}`, name: s.name })), ...planModels.map((m) => ({ id: m.id, name: m.name }))];
  const running = choices.map((c) => c.id);
  // Local models come first. Those that are not loaded are shown, but cannot answer.
  const asleep = state.models.filter((m) => m.installed && !running.includes(m.id)).map((m) => ({ id: m.id, name: t("chat.notLoaded", { name: m.name }), off: true }));
  const groups = [
    { name: t("chat.here"), list: [...choices.filter((c) => !/^(source|chatgpt):/.test(c.id)), ...asleep] },
    { name: t("chat.byKey"), list: choices.filter((c) => c.id.startsWith("source:")) },
    { name: t("chat.byPlan"), list: choices.filter((c) => c.id.startsWith("chatgpt:")) },
  ];
  const lastTeam = readTeam(chat.data?.modelId ?? "");
  const [team, setTeam] = useTeam(lastTeam, choices);
  const canTeam = choices.length > 1;
  const chosen = canTeam && (model === "team" || (!model && lastTeam)) ? "team" : choose(model === "team" ? "" : model, chat.data?.modelId ?? "", choices);
  const ready = chosen === "team" ? team.members.length > 1 && team.lead !== "" : chosen !== "";
  useEffect(() => () => abort.current?.abort(), []); // only stops listening, the server goes on writing
  useEffect(() => { if (follow.current) end.current?.scrollIntoView({ block: "end" }); }, [chat.data, live]);

  // A keyboard that opens takes room, the end stays in sight.
  useEffect(() => {
    const size = new ResizeObserver(() => { if (follow.current) end.current?.scrollIntoView({ block: "end" }); });
    size.observe(list.current!);
    return () => size.disconnect();
  }, []);

  const listen = async (question: string, ask: (signal: AbortSignal) => Promise<Response>) => {
    follow.current = true;
    const control = new AbortController();
    abort.current = control;
    let now: Live = { parts: [], steps: [], question, text: "", thinking: "", place: null, error: "", detail: "" };
    const update = (next: Partial<Live>) => { now = { ...now, ...next }; setLive(now); };
    update({});
    try {
      const r = await ask(control.signal);
      if (!r.ok && r.status !== 404) throw new ApiError(((await r.json().catch(() => ({}))) as { error?: string }).error ?? "unknown", r.status);
      if (r.ok) await readEvents(r, (type, d) => {
        if (type === "queue") update({ place: Number(d.place) });
        else if (type === "thinking") update({ thinking: now.thinking + String(d.text), place: null });
        else if (type === "text") update({ text: now.text + String(d.text), place: null });
        else if (type === "step") update({ steps: [...now.steps, d as unknown as Step], place: null });
        else if (type === "member") {
          const i = Number(d.index);
          const old = now.parts[i] ?? { modelId: String(d.modelId), name: String(d.name), text: "", error: "" };
          update({ parts: Object.assign([...now.parts], { [i]: { ...old, text: old.text + String(d.text ?? ""), error: String(d.error ?? ""), detail: String(d.detail ?? ""), done: Boolean(d.done) } }) });
        } else if (type === "error") update({ error: String(d.error), detail: String(d.detail ?? "") });
      });
    } catch (e) {
      if (control.signal.aborted) return;
      update({ error: e instanceof ApiError ? e.key : "offline" });
    }
    abort.current = undefined;
    chat.reload();
    onChange();
    // Keep the streamed text on screen until the stored version has arrived.
    setTimeout(() => setLive((l) => (l === now ? undefined : l)), 250);
  };

  const send = (text: string) => listen(text, (signal) => fetch(`/api/v1/chats/${id}/messages`, { method: "POST", signal, headers: { "Content-Type": "application/json" }, body: JSON.stringify({ modelId: chosen === "team" ? teamId(team) : chosen, text, web: web !== "no" }) }));
  // Coming back while the model still writes: listen again from the beginning.
  useEffect(() => {
    if (chat.data?.answering && !abort.current) void listen(chat.data.messages.findLast((m) => m.role === "user")?.text ?? "", (signal) => fetch(`/api/v1/chats/${id}/answer`, { signal }));
  }, [chat.data]);

  const speed = (v?: number | null) => v != null && <small className="muted">{n(v, 1)} {t("machine.speed")}</small>;
  const stored = chat.data?.messages ?? [];
  // The server stores the question first, so it must not appear twice.
  const shown = live && stored.at(-1)?.role === "user" && stored.at(-1)?.text === live.question ? stored.slice(0, -1) : stored;
  return (
    <section className="talk">
      <div className="messages" ref={list} onScroll={(e) => { const el = e.currentTarget; follow.current = el.scrollHeight - el.scrollTop - el.clientHeight < 60; }}>
        <Status of={chat} />
        {chat.data && !shown.length && !live && <div className="empty"><h2>{t("chat.start")}</h2><p>{t("chat.startHint")}</p></div>}
        {shown.map((m, i) => <article key={i} data-role={m.role}>{m.role === "user" ? <p>{m.text}</p> : <>{m.model && <small className="from">{state.models.find((x) => x.id === m.model)?.name ?? m.model}</small>}{m.parts && <Parts parts={m.parts} live={false} />}{m.steps && <Steps list={m.steps} />}{m.text && <Markdown text={m.text} />}{m.error && <Problem error={m.error} detail={m.detail} />}{speed(m.tokensPerSecond)}</>}</article>)}
        {live && <>
          <article data-role="user"><p>{live.question}</p></article>
          <article data-role="assistant" aria-live="polite">
            {live.parts.length > 0 && <Parts parts={live.parts} live />}
            {live.thinking && <details open={!live.text}><summary>{t("chat.thinking")}</summary><p>{live.thinking}</p></details>}
            {live.steps.length > 0 && <Steps list={live.steps} live={!live.text} />}
            {live.text ? <Markdown text={live.text} /> : !live.error && !(live.parts.length && live.parts.some((p) => !p.done)) && <p className="muted">{live.place ? t("chat.queue", { n: live.place }) : t(live.parts.length ? "team.compares" : "chat.waiting")}</p>}
            {live.error && <Problem error={live.error} detail={live.detail} />}
          </article>
        </>}
        <div ref={end} />
      </div>
      {choices.length > 0 ? (
        <form className="composer" onSubmit={submit((v, form) => { const text = v.text!.trim(); if (!text || live || !ready) return; form.reset(); void send(text); })}>
          {chosen === "team" && !live && <TeamPicker team={team} choices={choices} onChange={setTeam} />}
          <textarea name="text" rows={2} aria-label={t("chat.placeholder")} placeholder={t("chat.placeholder")} onKeyDown={(e) => { if (sends(e)) { e.preventDefault(); e.currentTarget.form!.requestSubmit(); } }} />
          <div>
            <select aria-label={t("chat.model")} value={chosen} onChange={(e) => setModel(e.target.value)}>{!chosen && <option value="" disabled>{t("chat.choose")}</option>}{canTeam && <option value="team">{t("team.option")}</option>}{groups.map((g) => g.list.length > 0 && <optgroup key={g.name} label={g.name}>{g.list.map((c) => <option key={c.id} value={c.id} disabled={"off" in c}>{c.name}</option>)}</optgroup>)}</select>
            {chosen !== "team" && <button type="button" className="quiet web" aria-pressed={web !== "no"} title={t("chat.webHint")} onClick={() => setWeb(web === "no" ? "yes" : "no")}><Icon name="search" />{t(web !== "no" ? "chat.webOn" : "chat.webOff")}</button>}
            <span className={!chosen ? "problem" : chosen === "team" || elsewhere(chosen) ? "muted" : "muted keys-hint"}>{!chosen ? t("chat.chooseWhy") : chosen.startsWith("source:") ? t("chat.leaves") : chosen.startsWith("chatgpt:") ? <>{t("chatgpt.inUse")} <a href={usagePage} target="_blank" rel="noreferrer">{t("chatgpt.usage")}</a></> : chosen === "team" ? t("team.what") : t("chat.keys")}</span>
            {live ? <button type="button" onClick={() => void attempt(api("POST", `chats/${id}/stop`))}><Icon name="stop" />{t("chat.stop")}</button> : <button className="accent" disabled={!ready}><Icon name="send" />{t("chat.send")}</button>}
          </div>
        </form>
      ) : <div className="composer none"><p>{t("chat.noModel")}</p><button onClick={() => view.set({ page: "overview" })}>{t("chat.toMachine")}</button></div>}
    </section>
  );
}

export default function ChatPage() {
  const t = useText();
  const chats = useResource<ChatHead[]>("chats");
  const [open, setOpen] = useKept("chat-open");
  const [made, setMade] = useState(""); // is not in the list yet
  const [first, setFirst] = useState({ chat: "", model: "" }); // only for that new conversation
  const [remove, setRemove] = useState<ChatHead>();
  const current = open && (open === made || chats.data?.some((c) => c.id === open)) ? open : chats.data?.[0]?.id;
  // Coming from a connected model, a fresh conversation begins with it.
  const wish = useStore(chatWith, (c) => c.modelId);
  useEffect(() => {
    if (!wish) return;
    chatWith.set({ modelId: "" });
    void create(wish);
  }, [wish]);
  const create = async (model = "") => {
    const chat = await attempt(api<{ id: string }>("POST", "chats", { title: "" }));
    if (chat) { setFirst({ chat: chat.id, model }); setMade(chat.id); setOpen(chat.id); chats.reload(); }
  };
  if (chats.error) return <div className="page"><h1>{t("nav.chat")}</h1><Status of={chats} /></div>;
  const head = chats.data?.find((c) => c.id === current);
  return (
    <div className="split">
      <Drawer label={t("phone.chats")} title={head?.title || t("chat.untitled")} action={<button className="quiet" aria-label={t("chat.new")} onClick={() => void create()}><Icon name="plus" /></button>}>
        <button onClick={() => void create()}><Icon name="plus" />{t("chat.new")}</button>
        <ul>{chats.data?.map((c) => (
          <li key={c.id} aria-current={c.id === current ? "true" : undefined}>
            <button className="quiet" onClick={() => setOpen(c.id)}>{c.title || t("chat.untitled")}</button>
            <button className="quiet" aria-label={t("chat.delete", { name: c.title || t("chat.untitled") })} onClick={() => setRemove(c)}><Icon name="trash" /></button>
          </li>
        ))}</ul>
      </Drawer>
      {current ? <Conversation key={current} id={current} first={first.chat === current ? first.model : ""} onChange={chats.reload} /> : chats.data && <div className="empty"><h2>{t("chat.none")}</h2><button className="accent" onClick={() => void create()}>{t("chat.new")}</button></div>}
      {remove && <Confirm title={t("chat.deleteTitle")} text={t("chat.deleteText", { name: remove.title || t("chat.untitled") })} yes={t("delete")} onYes={() => void attempt(api("DELETE", `chats/${remove.id}`)).then(() => { if (remove.id === current) setOpen(""); chats.reload(); })} onClose={() => setRemove(undefined)} />}
    </div>
  );
}
