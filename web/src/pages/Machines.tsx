// Computers at home that lend their graphics cards: connect them and take them away.
import { useState } from "react";
import { api, attempt } from "../lib/api";
import { Icon } from "../lib/icons";
import { server } from "../lib/server";
import { useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { Confirm, Field, submit } from "./parts";

export function MachineItems({ admin }: { admin: boolean }) {
  const t = useText();
  const machines = useStore(server, (s) => s.state?.net);
  const [remove, setRemove] = useState<{ id: number; name: string }>();
  const [kept, setKept] = useState("");
  return (
    <>
      {kept && <li><i className="mark" aria-hidden="true"><Icon name="overview" /></i><div><h2>{kept}</h2><p className="warning">{t("machines.kept")}</p></div><span /><div className="actions"><button className="quiet" onClick={() => setKept("")}>{t("close")}</button></div></li>}
      {machines?.map((m) => (
        <li key={m.id}>
          <i className="mark" aria-hidden="true"><Icon name="overview" /></i>
          <div><h2>{m.name}</h2><p className="muted">{m.address}</p><p className={m.online ? "muted" : "warning"}>{m.sealed ? t("machines.sealed") : m.online ? m.cards.join(", ") || t("machine.noCards") : t("machine.away")}</p></div>
          <span />
          {admin && <div className="actions"><button className="quiet" onClick={() => setRemove(m)}><Icon name="trash" />{t("machines.remove")}</button></div>}
        </li>
      ))}
      {remove && <Confirm title={t("machines.removeTitle", { name: remove.name })} text={t("machines.removeText")} yes={t("machines.remove")} onYes={() => void attempt(api<{ revoked: boolean }>("DELETE", `machines/${remove.id}`)).then((r) => { if (r && !r.revoked) setKept(remove.name); })} onClose={() => setRemove(undefined)} />}
    </>
  );
}

/** Connects the graphics cards of another computer of the house. */
export function MachineForm({ onClose }: { onClose: () => void }) {
  const t = useText();
  const [busy, setBusy] = useState(false);
  return (
    <form className="form connect" onSubmit={submit((v) => { setBusy(true); void attempt(api("POST", "machines", { name: v.name, address: v.address, code: v.code })).then((r) => { setBusy(false); if (r !== undefined) onClose(); }); })}>
      <p className="muted">{t("machines.intro")}</p>
      <Field label={t("user.name")} hint={t("machines.nameHint")}><input name="name" required maxLength={40} autoComplete="off" /></Field>
      <Field label={t("machines.address")} hint={t("machines.addressHint")}><input name="address" required placeholder="192.168.1.50" autoComplete="off" spellCheck={false} /></Field>
      <Field label={t("machines.code")} hint={t("machines.codeHint")}><input name="code" type="password" required autoComplete="off" spellCheck={false} /></Field>
      <div className="actions"><button type="button" onClick={onClose}>{t("cancel")}</button><button className="accent" disabled={busy}>{t("machines.connect")}</button></div>
    </form>
  );
}
