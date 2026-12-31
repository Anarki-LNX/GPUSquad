// People who may use this server. Only shown to admins.
import { useState } from "react";
import { api, attempt, useResource } from "../lib/api";
import { Icon } from "../lib/icons";
import { server } from "../lib/server";
import { useText } from "../lib/settings";
import { useStore } from "../lib/store";
import type { User } from "../lib/types";
import { Confirm, Field, Section, Status, submit } from "./parts";

export function UsersSection() {
  const t = useText();
  const me = useStore(server, (s) => s.info?.user?.id);
  const accounts = useStore(server, (s) => s.info?.accounts);
  const users = useResource<User[]>("users");
  const [adding, setAdding] = useState(false);
  const [remove, setRemove] = useState<User>();
  const change = (u: User, part: Partial<User>) => void attempt(api("PATCH", `users/${u.id}`, part)).then(users.reload);
  return (
    <Section title={t("users.title")} text={t("users.text")} action={users.data && !adding && <button onClick={() => setAdding(true)}><Icon name="plus" />{t("users.add")}</button>}>
      <Status of={users} />
      <ul className="rows people">{users.data?.map((u) => (
        <li key={u.id}>
          <div><b>{u.name}</b>{u.id === me && <p className="muted">{t("users.you")}</p>}{accounts && u.terminal && !u.account && <p className="warning">{t("users.noAccount")} <button className="quiet" onClick={() => void attempt(api("POST", `users/${u.id}/account`)).then(users.reload)}>{t("users.makeAccount")}</button></p>}</div>
            <label className="check"><input type="checkbox" checked={u.role === "admin"} onChange={(e) => change(u, { role: e.target.checked ? "admin" : "user" })} />{t("users.admin")}</label>
            <label className="check"><input type="checkbox" checked={u.terminal} onChange={(e) => change(u, { terminal: e.target.checked })} />{t("users.terminal")}</label>
            <button className="quiet" disabled={u.id === me} onClick={() => setRemove(u)}><Icon name="trash" />{t("delete")}</button>
        </li>
      ))}</ul>
      {adding && (
        <form className="form" onSubmit={submit((v) => void attempt(api("POST", "users", { name: v.name!.trim(), password: v.password, role: v.admin ? "admin" : "user", terminal: Boolean(v.terminal) })).then((r) => { if (r !== undefined) { setAdding(false); users.reload(); } }))}>
          <Field label={t("user.name")}><input name="name" required autoComplete="off" /></Field>
          <Field label={t("user.password")} hint={t("user.passwordHint")}><input name="password" type="password" required minLength={12} autoComplete="new-password" /></Field>
          <label className="check"><input type="checkbox" name="admin" />{t("users.admin")}</label>
          <label className="check"><input type="checkbox" name="terminal" />{t("users.terminal")}</label>
          <p className="muted">{t("users.terminalHint")}</p>
          <div className="actions"><button type="button" onClick={() => setAdding(false)}>{t("cancel")}</button><button className="accent">{t("users.add")}</button></div>
        </form>
      )}
      {remove && <Confirm title={t("users.deleteTitle", { name: remove.name })} text={t("users.deleteText")} yes={t("delete")} onYes={() => void attempt(api("DELETE", `users/${remove.id}`)).then(users.reload)} onClose={() => setRemove(undefined)} />}
    </Section>
  );
}
