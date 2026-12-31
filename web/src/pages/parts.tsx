// Building blocks that several pages share.
import { useEffect, useRef, type FormEvent, type ReactNode } from "react";
import type { Resource } from "../lib/api";
import { Icon } from "../lib/icons";
import { cancelJob, nameOf, server } from "../lib/server";
import { settings, useNumber, useText } from "../lib/settings";
import { useStore } from "../lib/store";

/** Shows why a list is empty: not built yet, failed, or still loading. */
export function Status({ of }: { of: Resource<unknown> }) {
  const t = useText();
  if (of.missing) return <div className="empty"><h2>{t("missing.title")}</h2><p>{t("missing.text")}</p></div>;
  if (of.error) return <div className="empty"><h2>{t("failed.title")}</h2><p>{t(`error.${of.error}`)}</p><button onClick={of.reload}>{t("again")}</button></div>;
  return null;
}

/** Formats a point in time in the current language. Numbers are Unix seconds. */
export function useTime() {
  const lang = useStore(settings, (s) => s.lang);
  return (at: string | number) => {
    const d = new Date(typeof at === "number" ? at * 1000 : at);
    const today = d.toDateString() === new Date().toDateString();
    return Number.isNaN(d.getTime()) ? "" : d.toLocaleString(lang, today ? { hour: "2-digit", minute: "2-digit" } : { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
  };
}

/** A question before something is lost. The first button is always the safe one. */
export function Confirm({ title, text, yes, onYes, onClose }: { title: string; text: string; yes: string; onYes: () => void; onClose: () => void }) {
  const t = useText();
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => dialog.current?.showModal(), []);
  return (
    <dialog ref={dialog} onClose={onClose}>
      <h2>{title}</h2><p>{text}</p>
      <div className="actions"><button autoFocus onClick={onClose}>{t("cancel")}</button><button className="danger" onClick={() => { onYes(); onClose(); }}>{yes}</button></div>
    </dialog>
  );
}

/** Every part of a page looks the same: title and explanation on the left, the
 * action on the right, the content below. */
export const Section = ({ title, text, action, children }: { title: string; text?: string; action?: ReactNode; children?: ReactNode }) => (
  <section className="panel"><header><div><h2>{title}</h2>{text && <p className="muted">{text}</p>}</div>{action}</header>{children}</section>
);

export const Field = ({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) => (
  <label className="field"><span>{label}</span>{children}{hint && <small>{hint}</small>}</label>
);

/** Reads a form as plain text values and keeps the page from reloading. */
export const submit = (run: (values: Record<string, string>, form: HTMLFormElement) => void) => (e: FormEvent<HTMLFormElement>) => {
  e.preventDefault();
  const form = e.currentTarget;
  run(Object.fromEntries([...new FormData(form)].map(([k, v]) => [k, String(v)])), form);
};

/** Long tasks with progress, for example downloads. */
export function JobList({ kinds }: { kinds: string[] }) {
  const t = useText();
  const n = useNumber();
  const state = useStore(server, (s) => s.state)!;
  const jobs = state.jobs.filter((j) => kinds.includes(j.kind));
  if (!jobs.length) return null;
  return (
    <ul className="jobs">{jobs.map((j) => (
      <li key={j.id}>
        <b>{j.title || nameOf(state, j.modelId)}</b>
        <span className={j.error ? "warning" : "muted"}>{j.error ? t(`error.${j.error}`) : `${t(`job.${j.kind}`)}, ${j.unit === "%" ? `${n(j.done)} %` : t("job.amount", { done: n(j.done / 1024, 1), total: n(j.total / 1024, 1) })}`}</span>
        <button className="quiet" onClick={() => void cancelJob(j.id)}><Icon name="close" />{t("cancel")}</button>
        <progress max={j.total || 1} value={j.done} />
      </li>
    ))}</ul>
  );
}
