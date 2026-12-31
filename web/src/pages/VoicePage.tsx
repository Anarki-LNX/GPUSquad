// Speaking with a model: press, say a sentence, hear the answer. Nothing is typed
// here, but everything can also be read.
import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError, attempt, readEvents, useResource } from "../lib/api";
import { Icon } from "../lib/icons";
import { Markdown } from "../lib/markdown";
import { nameOf, server } from "../lib/server";
import { settings, useKept, useText, view, type Lang } from "../lib/settings";
import { useStore } from "../lib/store";
import { Fan, type Mood } from "../voice/Fan";
import { openSpeaker, type Speaker } from "../voice/play";
import { obstacle, reasonOf, record } from "../voice/record";
import "../styles/voice.css";
import { usePlanModels } from "./ChatGPT";
import { choose, elsewhere } from "./choose";
import type { Source } from "./Providers";
import { Status } from "./parts";

/** What happens right now. Each has a word that is always shown. */
type Phase = "ready" | "opens" | "listens" | "hears" | "thinks" | "speaks";
const moods: Record<Phase, Mood> = { ready: "ready", opens: "ready", listens: "listens", hears: "thinks", thinks: "thinks", speaks: "speaks" };
interface Voice { ready: boolean; state: "asleep" | "starting" | "ready"; longest: number }

const post = async (path: string, signal: AbortSignal, body: BodyInit, type = "application/json"): Promise<Response> => {
  const r = await fetch(`/api/v1/${path}`, { method: "POST", signal, body, headers: { "Content-Type": type } });
  if (!r.ok) throw new ApiError(((await r.json().catch(() => ({}))) as { error?: string }).error ?? "unknown", r.status);
  return r;
};

/** Keeps the screen of a phone on while something is going on. */
function useAwake(on: boolean) {
  useEffect(() => {
    if (!on || !("wakeLock" in navigator)) return;
    const lock = navigator.wakeLock.request("screen").catch(() => undefined); // not granted, for example with a low battery
    return () => { void lock.then((l) => l?.release()); };
  }, [on]);
}

export default function VoicePage() {
  const t = useText();
  const state = useStore(server, (s) => s.state)!;
  const uiLang = useStore(settings, (s) => s.lang);
  const admin = useStore(server, (s) => s.info?.user?.role === "admin");
  const voice = useResource<Voice>("voice");
  const sources = useResource<Source[]>("sources");
  const planModels = usePlanModels();
  const [chosenLang, setLang] = useKept("voice-lang");
  const [model, setModel] = useKept("voice-model");
  const [chat, setChat] = useKept("voice-chat");
  const [phase, setPhase] = useState<Phase>("ready");
  const [heard, setHeard] = useState("");
  const [answer, setAnswer] = useState("");
  const [note, setNote] = useState(""); // key of a text: what went wrong
  const [slow, setSlow] = useState(false);
  const [place, setPlace] = useState(0);
  const lang: Lang = chosenLang === "de" || chosenLang === "en" ? chosenLang : uiLang;
  const choices = [...state.loaded.map((l) => ({ id: l.modelId, name: nameOf(state, l.modelId) })), ...(sources.data ?? []).map((s) => ({ id: `source:${s.id}`, name: s.name })), ...planModels];
  const chosen = choose(model, "", choices);
  const against = obstacle();

  const control = useRef<AbortController>(undefined);
  const finish = useRef<() => void>(() => {});
  const speaker = useRef<Speaker>(undefined);
  const loud = useRef(0);
  const waves = useRef(new Float32Array(1024));
  const meter = useRef<HTMLElement>(null);
  const phaseNow = useRef<Phase>("ready");
  const go = (p: Phase) => { phaseNow.current = p; setPhase(p); };
  const level = useCallback(() => {
    if (phaseNow.current !== "speaks" || !speaker.current) return loud.current;
    speaker.current.look(waves.current);
    let sum = 0;
    for (const v of waves.current) sum += v * v;
    return Math.min(1, Math.sqrt(sum / waves.current.length) * 5);
  }, []);
  useAwake(phase !== "ready");

  // Leaving the page or hiding it closes the microphone. An answer that is still
  // being written goes on and lies in the conversation.
  useEffect(() => {
    const hide = () => { if (document.hidden && (phaseNow.current === "listens" || phaseNow.current === "opens")) control.current?.abort(); };
    document.addEventListener("visibilitychange", hide);
    return () => { document.removeEventListener("visibilitychange", hide); control.current?.abort(); speaker.current?.close(); };
  }, []);
  // Loading the voice takes some seconds. Say so before somebody wonders.
  useEffect(() => {
    setSlow(false);
    if (phase !== "hears" && phase !== "thinks") return;
    const timer = setInterval(() => void api<Voice>("GET", "voice").then((v) => setSlow(v.state === "starting"), () => {}), 1500);
    return () => clearInterval(timer);
  }, [phase]);

  const stop = () => {
    control.current?.abort();
    if (chat && (phase === "thinks" || phase === "speaks")) void attempt(api("POST", `chats/${chat}/stop`));
  };
  useEffect(() => {
    const key = (e: KeyboardEvent) => { if (e.key === "Escape" && phaseNow.current !== "ready") stop(); };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  });

  /** Asks the question and speaks the answer while it is being written. */
  const ask = async (text: string, signal: AbortSignal) => {
    const send = async (fresh: boolean): Promise<[string, Response]> => {
      const id = !fresh && chat ? chat : String((await api<{ id: number | string }>("POST", "chats", { title: "" })).id);
      if (id !== chat) setChat(id);
      try {
        return [id, await post(`chats/${id}/messages`, signal, JSON.stringify({ modelId: chosen, text, spoken: lang }))];
      } catch (e) { // somebody has deleted the conversation in the meantime
        if (fresh || !(e instanceof ApiError && e.key === "not_found")) throw e;
        return send(true);
      }
    };
    const [id, response] = await send(false);
    let failed = "", written = "";
    const reading = readEvents(response, (type, d) => {
      if (type === "queue") setPlace(Number(d.place));
      else if (type === "text") { written += String(d.text); setPlace(0); setAnswer(written); }
      else if (type === "error") failed = `error.${String(d.error)}`;
    });
    const speaking = post(`voice/chats/${id}/sound`, signal, JSON.stringify({ lang })).then((r) => speaker.current!.play(r, signal, () => go("speaks")));
    const [read, spoken] = await Promise.allSettled([reading, speaking]);
    signal.throwIfAborted();
    if (read.status === "rejected") throw read.reason;
    if (failed) setNote(failed);
    else if (spoken.status === "rejected") setNote(spoken.reason instanceof ApiError && spoken.reason.key !== "speech_failed" ? `error.${spoken.reason.key}` : "voice.lost");
    else if (!spoken.value) setNote("voice.onlyText");
  };

  const talk = async () => {
    const mine = new AbortController(), { signal } = mine;
    control.current = mine;
    setNote(""); setPlace(0);
    go("opens");
    speaker.current ??= openSpeaker(44100);
    try {
      // The programs start while the person still speaks. Without room for them nobody has to speak in vain.
      const waking = post("voice/wake", signal, "");
      waking.catch(() => mine.abort("refused"));
      let recording;
      try {
        recording = await record(signal, voice.data?.longest ?? 60, (v) => { loud.current = v; meter.current?.style.setProperty("--level", String(v)); });
      } catch (e) {
        await waking;
        signal.throwIfAborted();
        setNote(reasonOf(e));
        return;
      }
      finish.current = recording.finish;
      go("listens"); setHeard(""); setAnswer("");
      const sound = await recording.sound.catch(async (e: unknown) => { await waking; throw e; });
      if (!sound) { setNote("voice.nothing"); return; }
      go("hears");
      const { text } = (await (await post("voice/hear", signal, sound, "application/octet-stream")).json()) as { text: string };
      if (!text) { setNote("voice.notUnderstood"); return; }
      setHeard(text);
      go("thinks");
      await ask(text, signal);
    } catch (e) {
      if (e instanceof ApiError) setNote(`error.${e.key}`);
      else if (!signal.aborted) setNote("error.offline");
    } finally {
      mine.abort();
      if (control.current === mine) { go("ready"); voice.reload(); }
    }
  };

  if (voice.error || voice.missing) return <div className="page"><h1>{t("nav.voice")}</h1><Status of={voice} /></div>;
  const blocked = against || (voice.data && !voice.data.ready ? "voice.notReady" : !chosen ? (choices.length ? "voice.choose" : "voice.noModel") : "");
  const names = state.loaded.map((l) => nameOf(state, l.modelId)).join(", ");
  const working = phase !== "ready";
  const word = phase === "thinks" && place > 0 ? t("voice.queue", { n: place }) : t(`voice.is.${phase}`);
  return (
    <div className="voice" data-phase={phase}>
      <header>
        <h1>{t("nav.voice")}</h1>
        <select aria-label={t("chat.model")} value={chosen} disabled={working || !choices.length} onChange={(e) => setModel(e.target.value)}>
          {!chosen && <option value="" disabled>{t("chat.choose")}</option>}
          {choices.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
        <div className="switch" role="radiogroup" aria-label={t("voice.language")}>
          {(["de", "en"] as const).map((l) => <button key={l} role="radio" aria-checked={lang === l} aria-pressed={lang === l} disabled={working} onClick={() => setLang(l)}>{t(`voice.${l}`)}</button>)}
        </div>
      </header>
      <div className="stage-of">
        <Fan mood={note && !working ? "trouble" : moods[phase]} level={level} />
        <p className="state-word" role="status">{blocked && !working ? t("voice.is.blocked") : word}</p>
        <i className="voice-meter" ref={meter} aria-hidden="true"><i /></i>
        {slow && <p className="muted">{t("voice.starting")}</p>}
      </div>
      <div className="words" aria-live="polite">
        {blocked && !working ? (
          <div className="trouble-of"><p>{t(blocked)}</p>
            {blocked === "voice.reload" && <button onClick={() => location.reload()}><Icon name="restart" />{t("voice.doReload")}</button>}
            {(blocked === "voice.noModel") && <button onClick={() => view.set({ page: "overview" })}>{t("chat.toMachine")}</button>}
            {blocked === "voice.notReady" && admin && <button onClick={() => view.set({ page: "modules" })}>{t("modules.open")}</button>}
          </div>
        ) : !heard && !answer && !note && <ul className="hints"><li>{t("voice.hintMicrophone")}</li><li>{t("voice.hintAnswer")}</li><li>{t("voice.hintVoice")}</li></ul>}
        {heard && <p className="heard"><small>{t("voice.heard")}</small>{heard}</p>}
        {answer && <div className="answer"><small>{t("voice.answer")}</small><Markdown text={answer} /></div>}
        {note && !working && <div className="trouble-of"><p>{t(note)}</p>
          {note === "error.no_free_card" && <>{names && <p className="muted">{t("voice.loadedNow", { names })}</p>}<button onClick={() => view.set({ page: "overview" })}>{t("voice.toMachine")}</button></>}
        </div>}
      </div>
      <footer>
        {elsewhere(chosen) && <p className="muted">{t("chat.leaves")}</p>}
        <div>
          <span>{phase === "listens" ? <button onClick={stop}><Icon name="close" />{t("voice.discard")}</button>
            : !working && chat && (heard || answer) && <button className="quiet" onClick={() => { setChat(""); setHeard(""); setAnswer(""); setNote(""); }}><Icon name="plus" />{t("voice.fresh")}</button>}</span>
          {phase === "ready" ? <button className="press" disabled={!!blocked || !voice.data} onClick={() => void talk()}><Icon name="voice" />{t("voice.speak")}</button>
            : phase === "listens" ? <button className="press" data-on="true" onClick={() => finish.current()}><Icon name="send" />{t("voice.done")}</button>
            : <button className="press" onClick={stop}><Icon name="stop" />{t("chat.stop")}</button>}
          <span>{!working && chat && (heard || answer) && <button className="quiet" onClick={() => { sessionStorage.setItem("chat-open", chat); view.set({ page: "chat" }); }}><Icon name="chat" />{t("voice.read")}</button>}</span>
        </div>
      </footer>
    </div>
  );
}
