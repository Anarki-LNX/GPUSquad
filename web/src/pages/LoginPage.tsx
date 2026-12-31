// First start and login. The setup code is shown on the computer itself, so that
// nobody else in the network can take over a fresh installation.
import { useState } from "react";
import { api, ApiError } from "../lib/api";
import { Brand } from "../lib/brand";
import { connect } from "../lib/server";
import { useText } from "../lib/settings";
import type { Info } from "../lib/types";
import { Field, submit } from "./parts";

export default function LoginPage({ info }: { info: Info }) {
  const t = useText();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const setup = info.setupNeeded;
  const send = submit((v) => {
    if (setup && v.password !== v.again) { setError("error.not_same"); return; }
    setBusy(true);
    setError("");
    api("POST", setup ? "setup" : "login", setup ? { code: v.code!.trim(), name: v.name!.trim(), password: v.password } : { name: v.name!.trim(), password: v.password })
      .then(connect, (e: unknown) => setError(`error.${e instanceof ApiError ? e.key : "unknown"}`)).finally(() => setBusy(false));
  });
  return (
    <main className="gate">
      <div className="gate-cable" aria-hidden="true" />
      <form onSubmit={send}>
        {setup ? <><Brand /><h1>{t("setup.title", { name: info.name })}</h1></> : <h1><Brand name={t("login.title", { name: info.name })} /></h1>}
        <p className="muted">{t(setup ? "setup.text" : "login.text")}</p>
        {!window.isSecureContext && <p className="warning">{t("insecure.hint")}</p>}
        {setup && <Field label={t("setup.code")} hint={t("setup.codeHint")}><input name="code" required autoFocus autoComplete="one-time-code" /></Field>}
        <Field label={t("user.name")}><input name="name" required autoFocus={!setup} autoComplete="username" /></Field>
        <Field label={t("user.password")} hint={setup ? t("user.passwordHint") : undefined}><input name="password" type="password" required minLength={setup ? 12 : undefined} autoComplete={setup ? "new-password" : "current-password"} /></Field>
        {setup && <Field label={t("user.again")}><input name="again" type="password" required autoComplete="new-password" /></Field>}
        {error && <p className="problem" role="alert">{t(error)}</p>}
        <button className="accent" disabled={busy}>{t(setup ? "setup.go" : "login.go")}</button>
      </form>
    </main>
  );
}
