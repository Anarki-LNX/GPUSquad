// Pictures: order one, leave, and come back when it is finished. Everybody sees
// only the own pictures.
import { useEffect, useRef, useState } from "react";
import { api, attempt, useResource } from "../lib/api";
import { Icon } from "../lib/icons";
import { atWork } from "../lib/fleet";
import { nameOf, server, unload } from "../lib/server";
import { usePainterText } from "../machine/Painter";
import { settings, useKept, useNumber, useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { usePlanModels } from "./ChatGPT";
import type { Source } from "./Providers";
import { Confirm, Field, Status, submit } from "./parts";

interface Picture {
  id: number; createdAt: number; state: "queued" | "working" | "done" | "failed"; wish: string; prompt: string; writer: string; safety: boolean;
  width: number; height: number; error: string; seconds: number; place: number; step: number; steps: number; waiting: boolean;
}
interface Pictures { ready: boolean; average: number | null; list: Picture[] }

const formats = ["wide", "square", "tall", "banner"] as const;
const open = (p: Picture) => p.state === "queued" || p.state === "working";
const fileOf = (p: Picture) => `/api/v1/pictures/${p.id}/file`;

function Tile({ of: p, average, onShow, onAgain, onRemove }: { of: Picture; average: number | null; onShow: () => void; onAgain: () => void; onRemove: () => void }) {
  const t = useText();
  const n = useNumber();
  // Reading the description comes before the first step and takes about as long as one.
  const part = p.state === "working" && !p.waiting ? (p.step + 0.5) / (p.steps + 1) : 0;
  const minutes = average ? Math.max(1, Math.ceil((average * (1 - part)) / 60)) : 0;
  return (
    <li className="picture" data-state={p.state}>
      <div className="canvas" style={{ aspectRatio: p.state === "done" ? `${p.width} / ${p.height}` : "16 / 9" }}>
        {p.state === "done" ? <button className="show" onClick={onShow} aria-label={t("pictures.show")}><img src={fileOf(p)} alt={p.wish} loading="lazy" /></button>
          : p.state === "failed" ? <p className="warning">{t(`error.${p.error}`)}</p>
          : <div className="progress"><b>{p.state === "queued" ? t("pictures.queued", { n: p.place }) : p.waiting ? t("pictures.waiting") : p.step === 0 ? t("pictures.reading") : `${n(Math.floor(part * 100))} %`}</b>
              {p.state === "working" && !p.waiting && minutes > 0 && <span>{t("pictures.left", { n: minutes })}</span>}<i><i style={{ width: `${part * 100}%` }} /></i></div>}
      </div>
      <p title={p.wish}>{p.wish}</p>
      <div className="actions">
        {p.state === "done" && <a className="button quiet" href={fileOf(p)} download={`bild-${p.id}.png`}><Icon name="load" />{t("pictures.save")}</a>}
        {!open(p) && <button className="quiet" onClick={onAgain}><Icon name="undo" />{t("pictures.again")}</button>}
        <button className="quiet" onClick={onRemove} aria-label={open(p) ? t("machine.cancel") : t("delete")}><Icon name={open(p) ? "close" : "trash"} />{open(p) && t("machine.cancel")}</button>
      </div>
    </li>
  );
}

export default function PicturesPage() {
  const t = useText();
  const n = useNumber();
  const lang = useStore(settings, (s) => s.lang);
  const state = useStore(server, (s) => s.state)!;
  const pictures = useResource<Pictures>("pictures");
  const sources = useResource<Source[]>("sources");
  const plans = usePlanModels();
  const [wish, setWish] = useKept("picture-wish");
  const [format, setFormat] = useState("wide");
  const [safety, setSafety] = useState(false);
  const [shown, setShown] = useState<Picture>();
  const [remove, setRemove] = useState<Picture>();
  const dialog = useRef<HTMLDialogElement>(null);
  const writers = [...state.loaded.map((l) => ({ id: l.modelId, name: nameOf(state, l.modelId) })), ...(sources.data ?? []).map((s) => ({ id: `source:${s.id}`, name: t("chat.connected", { name: s.name }) })), ...plans.map((m) => ({ id: m.id, name: `${m.name} (ChatGPT)` }))];
  const [writer, setWriter] = useState<string>();
  // Only a model of this house is taken by itself: others cost money or send the wish away.
  const chosen = writer !== undefined && (writer === "" || writers.some((w) => w.id === writer)) ? writer : state.loaded[0]?.modelId ?? "";
  const loading = state.jobs.find((j) => j.kind === "load" && !j.error);
  const busy = pictures.data?.list.some(open) ?? false;
  const { reload } = pictures;
  const order = async (count: number) => { if (await attempt(api("POST", "pictures", { wish, writer: chosen, format, safety, count })) !== undefined) reload(); };
  // Before a picture has to wait, the person decides whether a model goes for it.
  const painter = state.painters[0];
  const painterText = usePainterText(state);
  const [full, setFull] = useState(0);
  const question = useRef<HTMLDialogElement>(null);
  const safe = useRef<HTMLButtonElement>(null);
  useEffect(() => { if (full) { question.current?.showModal(); safe.current?.focus(); } else question.current?.close(); }, [full]);
  const makeRoom = async (id: string) => { const count = full; setFull(0); if (await unload(id) !== undefined) void order(count); };
  useEffect(() => {
    const timer = setInterval(() => { if (!document.hidden) reload(); }, busy ? 2000 : 20000);
    return () => clearInterval(timer);
  }, [busy]);
  useEffect(() => { if (shown) dialog.current?.showModal(); else dialog.current?.close(); }, [shown]);
  const kept = useRef<Pictures>(undefined);
  if (pictures.data) kept.current = pictures.data;
  const data = kept.current;
  if (pictures.missing || (pictures.error && !data)) return <div className="page"><h1>{t("nav.pictures")}</h1>{pictures.missing ? <p className="muted">{t("pictures.none")}</p> : <Status of={pictures} />}</div>;
  const date = (at: number) => new Date(at * 1000).toLocaleString(lang, { dateStyle: "medium", timeStyle: "short" });
  return (
    <div className="page pictures">
      <h1>{t("nav.pictures")}</h1>
      {data && !data.ready && <p className="warning">{t("error.no_painter")}</p>}
      <form className="order" onSubmit={submit((v) => { const count = Number(v.count); if (painter && !painter.paint && !painter.cards.length && !loading) setFull(count); else void order(count); })}>
        <Field label={t("pictures.wish")}><textarea name="wish" rows={3} required maxLength={2000} value={wish} onChange={(e) => setWish(e.target.value)} placeholder={t("pictures.example")} /></Field>
        <div className="choices">
          <fieldset aria-label={t("pictures.format")}>{formats.map((f) => <label key={f}><input type="radio" name="format" checked={f === format} onChange={() => setFormat(f)} /><i className="shape" data-format={f} />{t(`pictures.${f}`)}</label>)}</fieldset>
          <Field label={t("pictures.count")}><select name="count">{[1, 2, 3, 4].map((c) => <option key={c}>{c}</option>)}</select></Field>
          <Field label={t("pictures.writer")}><select value={chosen} onChange={(e) => setWriter(e.target.value)}><option value="">{t("pictures.noWriter")}</option>{writers.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}</select></Field>
          <label className="check"><input type="checkbox" checked={safety} onChange={(e) => setSafety(e.target.checked)} />{t("pictures.safety")}</label>
        </div>
        <div className="actions"><button className="accent" disabled={!data?.ready || !wish.trim()}><Icon name="pictures" />{t("pictures.order")}</button>
          <span className="muted">{t(/^(source|chatgpt):/.test(chosen) ? "pictures.leaves" : chosen ? "pictures.written" : loading && writer === undefined ? "pictures.soon" : "pictures.plain", { name: loading?.title ?? "" })} {data?.average ? t("pictures.average", { n: n(data.average / 60, data.average < 60 ? 1 : 0) }) : ""}</span></div>
        {painter && <p className={painter.cards.length || painter.paint ? "muted" : "warning"}>{painter.name}: {painterText(painter)}</p>}
        {!state.loaded.length && !loading && <p className="muted">{t("pictures.noModel")}</p>}
      </form>
      <dialog ref={question} onClose={() => setFull(0)}>
        <h2>{t("pictures.fullTitle")}</h2>
        <p>{t(painter?.blockers?.length ? "pictures.fullText" : "pictures.fullNone", { name: painter?.name ?? "", gb: n((painter?.needMiB ?? 0) / 1024, 1) })}</p>
        {painter?.blockers?.map((id) => {
          const model = state.loaded.find((l) => l.modelId === id);
          return <div key={id} className="blocker"><span><b>{nameOf(state, id)}</b><small className={model && atWork(model) ? "warning" : "muted"}>{t(model && atWork(model) ? "pictures.blockerWorks" : id === chosen ? "pictures.blockerWrites" : "pictures.blockerRests")}</small></span><button onClick={() => void makeRoom(id)}><Icon name="eject" />{t("pictures.makeRoom")}</button></div>;
        })}
        <div className="actions"><button onClick={() => setFull(0)}>{t("cancel")}</button><button className="accent" ref={safe} onClick={() => { void order(full); setFull(0); }}>{t("pictures.wait")}</button></div>
      </dialog>
      {data?.list.length === 0 && <div className="empty"><h2>{t("pictures.empty")}</h2><p>{t("pictures.emptyHint")}</p></div>}
      <ul className="gallery">{data?.list.map((p) => <Tile key={p.id} of={p} average={data.average} onShow={() => setShown(p)} onAgain={() => { setWish(p.wish); setSafety(p.safety); document.querySelector(".pictures")?.scrollTo({ top: 0, behavior: "smooth" }); }} onRemove={() => (open(p) || p.state === "failed" ? void attempt(api("DELETE", `pictures/${p.id}`)).then(reload) : setRemove(p))} />)}</ul>
      <dialog className="big" ref={dialog} onClose={() => setShown(undefined)} onClick={(e) => { if (e.target === dialog.current) setShown(undefined); }}>
        {shown && <><img src={fileOf(shown)} alt={shown.wish} />
          <div><p><b>{shown.wish}</b></p><p className="muted">{date(shown.createdAt)}, {shown.width} x {shown.height}, {t("pictures.took", { n: n(shown.seconds / 60, 1) })}</p>
            {shown.prompt === shown.wish && <p className="muted">{t("pictures.asWished")}</p>}
            {shown.prompt !== shown.wish && <details><summary>{t("pictures.prompt")}</summary><p>{shown.prompt}</p></details>}
            <div className="actions"><a className="button" href={fileOf(shown)} download={`bild-${shown.id}.png`}><Icon name="load" />{t("pictures.save")}</a><button onClick={() => setShown(undefined)}>{t("machine.dismiss")}</button></div></div></>}
      </dialog>
      {remove && <Confirm title={t("pictures.deleteTitle")} text={t("pictures.deleteText")} yes={t("delete")} onYes={() => void attempt(api("DELETE", `pictures/${remove.id}`)).then(reload)} onClose={() => setRemove(undefined)} />}
    </div>
  );
}
