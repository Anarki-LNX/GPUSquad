// The own ChatGPT plan instead of an API key. OpenAI returns to an address that
// only exists on this device, so the person brings that address back by hand.
import { useState } from "react";
import { api, attempt, notice, useResource, type Resource } from "../lib/api";
import { Icon } from "../lib/icons";
import { Logo } from "../lib/logos";
import { useText, view } from "../lib/settings";
import { chatWith, Tested, useTests, Where } from "./Providers";
import { Confirm, Field, submit } from "./parts";

export interface Plan { id: number; email: string; active: boolean }
export const usagePage = "https://chatgpt.com/settings/usage";

/** Signs in to a plan, or again to a known one. */
export function PlanForm({ again = 0, onClose, onDone }: { again?: number; onClose: () => void; onDone: () => void }) {
  const t = useText();
  const [address, setAddress] = useState("");
  const [busy, setBusy] = useState(false);
  const finish = (from: string) => { setBusy(true); void attempt(api("POST", "chatgpt/finish", { address: from })).then((r) => { setBusy(false); if (r === undefined) return; notice.set({ key: "chatgpt.using", at: Date.now() }); onDone(); }); };
  // One click instead of finding the field; the browser asks before it allows this.
  const paste = () => void navigator.clipboard.readText().then((text) => (text.trim().startsWith("http://127.0.0.1:1455/") ? finish(text) : notice.set({ key: "chatgpt.notCopied", at: Date.now() })), () => notice.set({ key: "chatgpt.notCopied", at: Date.now() }));
  const begin = () => attempt(api<{ url: string }>("POST", "chatgpt/login", { id: again })).then((r) => r && setAddress(r.url));
  return (
    <form className="form connect" onSubmit={submit((v) => finish(v.address!))}>
      <p className="muted">{t("chatgpt.what")}</p>
      <ol className="steps">
        <li><p>{t("chatgpt.step1")}</p>
          {address ? <a className="button chatgpt" data-oai-siwc-button="" href={address} target="_blank" rel="noreferrer"><Logo kind="chatgpt" host="" />{t("chatgpt.continue")}</a> : <button type="button" onClick={() => void begin()}>{t("chatgpt.prepare")}</button>}</li>
        <li><p>{t("chatgpt.step2")}</p></li>
        <li><p>{t("chatgpt.step3")}</p>{navigator.clipboard && <button type="button" disabled={busy || !address} onClick={paste}>{t("chatgpt.paste")}</button>}<Field label={t("chatgpt.address")}><input name="address" required autoComplete="off" spellCheck={false} placeholder="http://127.0.0.1:1455/auth/callback?…" /></Field></li>
      </ol>
      <div className="actions"><button type="button" onClick={onClose}>{t("cancel")}</button><button className="accent" disabled={busy || !address}>{t("machines.connect")}</button></div>
    </form>
  );
}

export function PlanItems({ plans }: { plans: Resource<Plan[]> }) {
  const t = useText();
  const [remove, setRemove] = useState<Plan>();
  const [again, setAgain] = useState(0);
  const [tests, test] = useTests("chatgpt");
  return (
    <>
      {plans.data?.map((p) => (
        <li key={p.id}>
          <i className="mark" aria-hidden="true"><Logo kind="chatgpt" host="" /></i>
          <div><h2>ChatGPT</h2><p className="muted">{p.email}</p><p className={p.active ? "muted" : "warning"}>{t(p.active ? "chatgpt.own" : "error.chatgpt_login")}</p><Tested of={tests[p.id]} /></div>
          <Where pays="sources.byPlan" />
          <div className="actions">
            {p.active && <button onClick={() => { chatWith.set({ modelId: `chatgpt:${p.id}` }); view.set({ page: "chat" }); }}><Icon name="chat" />{t("sources.chat")}</button>}
            {!p.active && <button onClick={() => setAgain(p.id)}>{t("chatgpt.again")}</button>}
            {p.active && <button className="quiet" onClick={() => void test(p.id)}><Icon name="speed" />{t("sources.test")}</button>}
            <button className="quiet" onClick={() => setRemove(p)}><Icon name="leave" />{t("chatgpt.leave")}</button>
            <a className="button quiet" href={usagePage} target="_blank" rel="noreferrer"><Icon name="settings" />{t("chatgpt.usage")}</a>
          </div>
          {again === p.id && <PlanForm again={p.id} onClose={() => setAgain(0)} onDone={() => { setAgain(0); plans.reload(); }} />}
        </li>
      ))}
      {remove && <Confirm title={t("chatgpt.leaveTitle")} text={t("chatgpt.leaveText", { name: remove.email })} yes={t("chatgpt.leave")} onYes={() => void attempt(api<{ revoked: boolean }>("DELETE", `chatgpt/${remove.id}`)).then((r) => { if (r && !r.revoked) notice.set({ key: "chatgpt.notRevoked", at: Date.now() }); plans.reload(); })} onClose={() => setRemove(undefined)} />}
    </>
  );
}

/** Models of the own plans for the choice in a conversation. */
export const usePlanModels = () => useResource<{ id: string; name: string }[]>("chatgpt/models").data ?? [];
