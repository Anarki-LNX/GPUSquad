// Keys with which other programs may use this server.
import { useState } from "react";
import { api, attempt, useResource } from "../lib/api";
import { Icon } from "../lib/icons";
import { useText } from "../lib/settings";
import { Confirm, Section, Status, submit, useTime } from "./parts";

interface Key { id: string; name: string; createdAt?: number }

function Keys() {
  const t = useText();
  const time = useTime();
  const keys = useResource<Key[]>("keys");
  const [fresh, setFresh] = useState("");
  const [remove, setRemove] = useState<Key>();
  return (
    <Section title={t("keys.title")} text={t("keys.text", { url: `${location.origin}/v1` })}>
      <Status of={keys} />
      {fresh && <div className="fresh"><p>{t("keys.once")}</p><code>{fresh}</code><div className="actions">{navigator.clipboard && <button onClick={() => void navigator.clipboard.writeText(fresh)}>{t("copy")}</button>}<button className="quiet" onClick={() => setFresh("")}>{t("keys.saved")}</button></div></div>}
      <ul className="rows keys">{keys.data?.map((k) => <li key={k.id}><b>{k.name}</b><span className="muted">{k.createdAt && t("keys.since", { at: time(k.createdAt) })}</span><button className="quiet" onClick={() => setRemove(k)}><Icon name="trash" />{t("keys.revoke")}</button></li>)}</ul>
      {keys.data && <form className="row" onSubmit={submit((v, form) => void attempt(api<{ key: string }>("POST", "keys", { name: v.name!.trim() })).then((r) => { if (r) { setFresh(r.key); form.reset(); keys.reload(); } }))}><input name="name" required aria-label={t("keys.name")} placeholder={t("keys.name")} /><button><Icon name="key" />{t("keys.create")}</button></form>}
      {remove && <Confirm title={t("keys.revokeTitle", { name: remove.name })} text={t("keys.revokeText")} yes={t("keys.revoke")} onYes={() => void attempt(api("DELETE", `keys/${remove.id}`)).then(keys.reload)} onClose={() => setRemove(undefined)} />}
    </Section>
  );
}

export default function SourcesPage() {
  const t = useText();
  return <div className="page"><h1>{t("nav.sources")}</h1><Keys /></div>;
}
