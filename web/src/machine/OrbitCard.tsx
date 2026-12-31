// A socket on the shared drawing surface. Only the server determines placement.
import { useId, useRef } from "react";
import { Icon } from "../lib/icons";
import { useNumber, useText } from "../lib/settings";
import { fanStill, type CardProps } from "./GraphicsCard";
import { OrbitChip } from "./OrbitChip";

export function OrbitCard({ card, number, blocks, rate, preview, layers, verdict, paint, reads, fills }: CardProps) {
  const t = useText();
  const n = useNumber();
  const title = useId();
  const dialog = useRef<HTMLDialogElement>(null);
  const { lost, away, asleep, loadPct, fanRpm, tempC, vramTotalMiB: total, vramUsedMiB: used } = card;
  // A sleeping card only saves power. It wakes up as soon as a model lands on it.
  const gone = !!(lost || away);
  const off = gone || !!asleep;
  const busy = !off && ((loadPct ?? 0) > 5 || blocks.some((b) => b.work) || !!fills);
  const still = !off && fanStill(card);
  const status = lost ? "card.lost" : away ? "machine.away" : asleep ? "card.asleep" : busy ? "orbit.busy" : "machine.rests";
  const size = preview?.miB ?? used;
  const fraction = size != null && total && !gone ? Math.max(0, Math.min(1, size / total)) : null;
  const name = [card.name, card.place].filter(Boolean).join(" · ");
  const activity = gone || (off && !preview) ? t(status) : preview ? t(layers === 1 ? "card.layer" : "card.layers", { n: layers ?? 0 }) :
    blocks.map((b) => b.name).join(", ") || t(fills ? "card.fills" : card.reserved ? "painter.kept" : "card.idle");
  const values = [
    [t("card.temp"), tempC, "°C", 0],
    [t("card.power"), card.powerW, "W", 0],
    [t("card.load"), loadPct, "%", 0],
    [t("card.fan"), fanRpm, t("card.rpm"), 0],
    [t("card.voltage"), card.voltageV, "V", 2],
    [t("machine.speed"), off ? null : rate, t("card.tps"), 1],
  ] as const;
  const sensors = (full: boolean) => (
    <dl>{values.map(([label, value, unit, digits], i) => (
      <div key={label} title={label} data-alarm={(i === 0 && (tempC ?? 0) >= 80) || (i === 3 && still)}>
        <dt className={full ? undefined : "hidden"}>{label}</dt>
        <dd>{i === 5 && !rate && (paint || reads) ? (paint?.step ? `${paint.step}/${paint.steps}` : t("card.reads")) :
          value == null ? <span title={n(null)}>–</span> : <>{n(value, digits)}<small>{unit}</small></>}</dd>
      </div>
    ))}</dl>
  );
  return (
    <article className="orbit-card" data-card={card.id} data-drop={gone ? undefined : card.id}
      data-work={busy} data-off={off && !preview} data-verdict={verdict} data-preview={!!preview}>
      <i className="orbit-port" data-socket={card.id} />
      <button className="orbit-open"
        aria-haspopup="dialog" onClick={() => dialog.current?.showModal()}>
        <OrbitChip number={number} fraction={fraction} />
        <span title={name}><b>{name}</b><Icon name="plus" /></span>
        <span className="hidden">{t("orbit.details", { n: String(number).padStart(2, "0") })}</span>
      </button>
      {lost ? <p className="orbit-lost"><strong>{activity}</strong> {t("card.lostHint")}</p> : <>
        {sensors(false)}
        <div className="orbit-memory">
          <div><b>{preview ? t("orbit.preview") : "VRAM"}</b><span>{fraction == null || size == null || !total ? n(null) : `${n(size / 1024, 1)} / ${n(total / 1024, 1)} GB`}</span></div>
          <i><i style={{ width: `${(fraction ?? 0) * 100}%` }} /></i>
          <p title={activity}>{activity}</p>
        </div>
        {still && <strong role="alert">{t("card.still")}</strong>}
      </>}
      <dialog ref={dialog} className="orbit-details" aria-labelledby={title}>
        <header><h2 id={title}>{t("rates.cardName", { n: number })} · {name}</h2>
          <button className="quiet" aria-label={t("close")} onClick={() => dialog.current?.close()}><Icon name="close" /></button>
        </header>
        <p>{[t(status), card.link].filter(Boolean).join(" · ")}</p>
        {lost ? <strong>{t("card.lostHint")}</strong> : <>
          {sensors(true)}
          {still && <strong>{t("card.still")}</strong>}
          <h3>{t("orbit.stack")}</h3>
          {used != null && total != null && <p>VRAM · {t("card.vram", { used: n(used / 1024, 1), total: n(total / 1024, 1) })}</p>}
          {blocks.length ? <ul>{blocks.map((b) => (
            <li key={b.modelId}><b>{b.name}</b><span>{b.modelId !== "painter" && <>≈ {t(b.layers === 1 ? "card.layer" : "card.layers", { n: b.layers })} · </>}{n(b.miB / 1024, 2)} GB</span></li>
          ))}</ul> : <p>{t(card.reserved ? "painter.kept" : "card.idle")}</p>}
        </>}
      </dialog>
    </article>
  );
}
