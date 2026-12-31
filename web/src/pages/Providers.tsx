// Models of external providers and own servers that are reached through an API.
import { useEffect, useState } from "react";
import { api, ApiError, attempt, type Resource } from "../lib/api";
import { Icon } from "../lib/icons";
import { Logo } from "../lib/logos";
import { useNumber, useText, view } from "../lib/settings";
import { createStore } from "../lib/store";
import { Confirm, Field, submit } from "./parts";

/** The model with which the next conversation should begin. */
export const chatWith = createStore<{ modelId: string }>({ modelId: "" });

export interface Source { id: number; kind: string; name: string; url: string; model: string; keyHint: string }
interface Test { key: string; ms?: number }

/** Tests connections one by one and remembers the results. */
export function useTests(path: "sources" | "chatgpt"): [Record<number, Test>, (id: number) => Promise<void>] {
  const [tests, setTests] = useState<Record<number, Test>>({});
  return [tests, async (id) => {
    setTests((o) => ({ ...o, [id]: { key: "sources.testing" } }));
    const start = performance.now();
    const r = await api<{ ok: boolean; error?: string }>("POST", `${path}/${id}/test`).catch((e: unknown) => ({ ok: false, error: e instanceof ApiError ? e.key : "unknown" }));
    setTests((o) => ({ ...o, [id]: r.ok ? { key: "sources.works", ms: performance.now() - start } : { key: `error.${r.error ?? "unknown"}` } }));
  }];
}

export function Tested({ of: x }: { of: Test | undefined }) {
  const t = useText();
  const n = useNumber();
  return x ? <p data-state={x.key}>{t(x.key)}{x.ms !== undefined && ` ${t("sources.took", { s: n(x.ms / 1000, 1) })}`}</p> : null;
}

/** Where an external model runs and how it is paid, the same for all of them. */
export function Where({ pays }: { pays: string }) {
  const t = useText();
  return <dl><div><dt>{t("sources.runs")}</dt><dd className="none">{t("sources.elsewhere")}</dd></div><div><dt>{t("external.pay")}</dt><dd className="none">{t(pays)}</dd></div></dl>;
}

/** Connected models: they run elsewhere and are reached through an API. */
export function ProviderItems({ sources, admin }: { sources: Resource<Source[]>; admin: boolean }) {
  const t = useText();
  const [remove, setRemove] = useState<Source>();
  const [tests, test] = useTests("sources");
  return (
    <>
      {sources.data?.map((s) => (
        <li key={s.id}>
          <i className="mark" aria-hidden="true"><Logo kind={s.kind} host={new URL(s.url).host} /></i>
          <div><h2>{s.name}</h2><p className="muted">{t(`sources.${s.kind}`)}, {s.model}</p><p className="muted">{new URL(s.url).host}{s.keyHint && `, ${t("sources.key", { hint: s.keyHint })}`}</p>
            <Tested of={tests[s.id]} /></div>
          <Where pays={s.kind === "compatible" ? "sources.byProvider" : "sources.perUse"} />
          <div className="actions">
            <button onClick={() => { chatWith.set({ modelId: `source:${s.id}` }); view.set({ page: "chat" }); }}><Icon name="chat" />{t("sources.chat")}</button>
            {admin && <button className="quiet" onClick={() => void test(s.id)}><Icon name="speed" />{t("sources.test")}</button>}
            {admin && <button className="quiet" onClick={() => setRemove(s)}><Icon name="trash" />{t("delete")}</button>}
          </div>
        </li>
      ))}
      {remove && <Confirm title={t("sources.deleteTitle", { name: remove.name })} text={t("sources.deleteText")} yes={t("delete")} onYes={() => void attempt(api("DELETE", `sources/${remove.id}`)).then(sources.reload)} onClose={() => setRemove(undefined)} />}
    </>
  );
}

/** Providers that speak the interface of OpenAI, with the address of it. */
const known: Record<string, string> = {
  OpenRouter: "https://openrouter.ai/api/v1", Mistral: "https://api.mistral.ai/v1", "Google Gemini": "https://generativelanguage.googleapis.com/v1beta/openai",
  Groq: "https://api.groq.com/openai/v1", DeepSeek: "https://api.deepseek.com/v1", xAI: "https://api.x.ai/v1",
};

interface Offer { id: string; name: string }

/** Connects a model. kind is openai, anthropic or other: any service with the
 * interface of OpenAI, also a program like LM Studio at home. The key comes
 * first, because the provider then says which models it may use. */
export function ProviderForm({ kind, onClose, onDone }: { kind: string; onClose: () => void; onDone: () => void }) {
  const t = useText();
  const other = kind === "other";
  const [picked, setPicked] = useState(other ? "OpenRouter" : "");
  const [address, setAddress] = useState(known[picked] ?? "");
  const [key, setKey] = useState("");
  const [offers, setOffers] = useState<Offer[]>();
  const [problem, setProblem] = useState("");
  const [asking, setAsking] = useState(false);
  const [typed, setTyped] = useState(false);
  const free = other && !picked;
  const what = other ? "compatible" : kind;
  const ready = (free || key.trim().length > 15) && (!other || /^https?:\/\/[^/]+/.test(address));
  useEffect(() => {
    setOffers(undefined);
    setProblem("");
    if (!ready) return;
    let gone = false;
    const timer = setTimeout(() => {
      setAsking(true);
      api<Offer[]>("POST", "sources/models", { kind: what, url: address, key }).then((list) => { if (!gone) setOffers(list); }, (e: unknown) => { if (!gone) setProblem(e instanceof ApiError ? e.key : "unknown"); }).finally(() => { if (!gone) setAsking(false); });
    }, 500); // not at every letter
    return () => { gone = true; clearTimeout(timer); setAsking(false); };
  }, [what, address, key, ready]);
  const byHand = typed || !!problem && problem !== "wrong_key" || offers?.length === 0;
  return (
    <form className="form connect" onSubmit={submit((v) => void attempt(api("POST", "sources", { name: v.name, model: v.model, key, kind: what, url: address })).then((r) => { if (r !== undefined) onDone(); }))}>
      <p className="muted">{t("sources.privacy")}</p>
      {other && <>
        <Field label={t("sources.provider")}><select value={picked} onChange={(e) => { setPicked(e.target.value); setAddress(known[e.target.value] ?? ""); }}>{Object.keys(known).map((k) => <option key={k}>{k}</option>)}<option value="">{t("sources.elseProvider")}</option></select></Field>
        <Field label={t("sources.url")} hint={t("sources.urlHint")}><input type="url" required value={address} onChange={(e) => setAddress(e.target.value.trim())} placeholder="https://" /></Field>
      </>}
      <Field label={t(free ? "sources.apiKeyFree" : "sources.apiKey")} hint={`${t(`sources.${kind}Key`)} ${t("sources.keyHint")}`}><input type="password" autoComplete="off" autoFocus={!other} required={!free} value={key} onChange={(e) => setKey(e.target.value)} /></Field>
      {asking && <p className="muted" role="status">{t("sources.asking")}</p>}
      {problem && <p className="warning" role="alert">{t(`error.${problem}`)}</p>}
      {(byHand || offers) && <>
        <Field label={t("chat.model")} hint={byHand ? t("sources.modelHint") : t("sources.found", { n: offers!.length })}>{byHand ? <input name="model" required autoComplete="off" spellCheck={false} /> : <select name="model" required>{offers!.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}</select>}</Field>
        {!byHand && <button type="button" className="quiet" onClick={() => setTyped(true)}>{t("sources.typeModel")}</button>}
        <Field label={t("user.name")} hint={t("sources.nameHint")}><input key={picked} name="name" required defaultValue={other ? picked : t(`sources.${kind}`)} /></Field>
      </>}
      <div className="actions"><button type="button" onClick={onClose}>{t("cancel")}</button><button className="accent" disabled={!byHand && !offers}>{t("machines.connect")}</button></div>
    </form>
  );
}
