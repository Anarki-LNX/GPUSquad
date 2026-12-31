// Who did what and when, newest first.
import { useState } from "react";
import { api, attempt, useResource } from "../lib/api";
import { translate, useText, settings } from "../lib/settings";
import { useStore } from "../lib/store";
import { Section, Status, useTime } from "./parts";

interface Entry { id: number; at: number; user: string; action: string; target: string; detail: string }

export default function LogsPage() {
  const t = useText();
  const time = useTime();
  const lang = useStore(settings, (s) => s.lang);
  const first = useResource<Entry[]>("log");
  const [older, setOlder] = useState<Entry[]>([]);
  const [done, setDone] = useState(false);
  const entries = [...(first.data ?? []), ...older];
  const more = async () => {
    const next = await attempt(api<Entry[]>("GET", `log?before=${entries.at(-1)!.id}`));
    if (next) { setOlder([...older, ...next]); setDone(next.length < 100); }
  };
  const actionOf = (a: string) => { const key = `log.${a}`; const text = translate(lang, key); return text === key ? a : text; };
  return (
    <div className="page">
      <h1>{t("nav.logs")}</h1>
      <Section title={t("logs.title")} text={t("logs.text")}>
      <Status of={first} />
      {first.data?.length === 0 && <p className="muted">{t("logs.empty")}</p>}
      {entries.length > 0 && <table>
        <thead><tr><th>{t("logs.when")}</th><th>{t("logs.who")}</th><th>{t("logs.what")}</th></tr></thead>
        <tbody>{entries.map((e) => <tr key={e.id}><td>{time(e.at)}</td><td>{e.user || t("unknown")}</td><td>{actionOf(e.action)}{e.target && <> <b>{e.target}</b></>}{e.detail && <span className="muted"> {e.detail}</span>}</td></tr>)}</tbody>
      </table>}
      {!done && (first.data?.length ?? 0) >= 100 && <button onClick={() => void more()}>{t("logs.more")}</button>}
      </Section>
    </div>
  );
}
