// A front-facing cooler. The illuminated arc tracks load, not fan speed.
import { memo, useId } from "react";
import { Brand } from "../lib/brand";
import { useNumber, useText } from "../lib/settings";
import { fanStill, type CardProps } from "./GraphicsCard";

const Turbine = memo(function Turbine({ rpm, load }: { rpm?: number | null; load: number | null }) {
  const id = useId();
  return (
    <div className="turbine" aria-hidden="true">
      <svg viewBox="-60 -60 120 120">
        <defs>
          <linearGradient id={id} x2="95%" y2="30%">
            <stop stopColor="var(--muted)" />
            <stop offset=".18" stopColor="var(--metal)" />
            <stop offset=".72" stopColor="var(--glass-3)" />
            <stop offset="1" stopColor="var(--well)" />
          </linearGradient>
        </defs>
        <circle r="56" fill="none" stroke="var(--edge)" strokeWidth="3" strokeDasharray="1 3" />
        <circle r="56" fill="none" stroke="currentColor" strokeWidth="3" pathLength="100" strokeDasharray={`${Math.min(100, Math.max(0, load ?? 0))} 100`} transform="rotate(-90)" />
        <circle r="50" fill="var(--well)" stroke="var(--metal)" />
        <g className="impeller" style={rpm && rpm > 0 ? { animationDuration: `${Math.min(3, Math.max(0.35, 900 / rpm))}s` } : { animation: "none" }}>
          {[0, 60, 120, 180, 240, 300].map((a) => (
            <g key={a} transform={`rotate(${a})`}>
              <path d="M-14 -10Q-26 -34 -8 -47A48 48 0 0 1 23 -42Q0 -32 2 -13Z" fill={`url(#${id})`} />
              <path d="M-14 -10Q-26 -34 -8 -47L-5 -47Q-22 -35 -11 -12Z" fill="var(--edge)" />
              <path d="M-1 -15Q-4 -32 23 -42Q0 -32 2 -13Z" fill="currentColor" />
            </g>
          ))}
        </g>
        <circle r="17" stroke="var(--metal)" fill="var(--bg)" />
      </svg>
      <Brand />
    </div>
  );
});

export function SquadCard({ card, number, blocks, rate, preview, layers, verdict, paint, reads, fills }: CardProps) {
  const t = useText();
  const n = useNumber();
  const { lost, away, asleep, loadPct, fanRpm, tempC, vramTotalMiB: total, vramUsedMiB: used } = card;
  const unavailable = !!(lost || away || asleep);
  const busy = !unavailable && ((loadPct ?? 0) > 5 || blocks.some((b) => b.work) || !!fills);
  const still = !unavailable && fanStill(card);
  const status = lost ? "card.lost" : away ? "machine.away" : asleep ? "card.asleep" : busy ? "machine.works" : "machine.rests";
  const metric = (label: string, value: number | null | undefined, unit: string, digits = 0, alarm = false) => (
    <div title={label} data-alarm={alarm}><dt className="hidden">{label}</dt>
      <dd>{value == null ? <span title={unavailable ? t(status) : n(null)}>–</span> : <>{n(value, digits)}<small>{unit}</small></>}</dd>
    </div>
  );
  const memory = total != null && used != null ? t("card.vram", { used: n(used / 1024, 1), total: n(total / 1024, 1) }) : n(null);
  const share = (size: number) => total ? Math.min(100, Math.max(0, size / total * 100)) + "%" : "0%";
  const assignment = unavailable ? t(status) : preview ? t(layers === 1 ? "card.layer" : "card.layers", { n: layers ?? 0 })
    : blocks.map((b) => b.name).join(", ") || t(fills ? "card.fills" : card.reserved ? "painter.kept" : "card.idle");
  return (
    <article className="squad-card" data-card={card.id} data-drop={lost ? undefined : card.id} data-work={busy} data-off={unavailable} data-verdict={verdict}>
      <i className="port" data-socket={card.id} />
      <header>
        <b><span className="hidden">{t("rates.cardName", { n: number })}</span><span aria-hidden="true">{String(number).padStart(2, "0")}</span></b>
        <h3 title={[card.name, card.place, card.link].filter(Boolean).join(" · ")}>{card.name}{card.place && ` · ${card.place}`}</h3>
        <i title={t(status)}><span className="hidden">{t(status)}</span></i>
      </header>
      <div className="shroud" title={t("card.load") + " · " + (loadPct == null || unavailable ? n(null) : n(loadPct) + " %")}><Turbine rpm={busy ? fanRpm : 0} load={unavailable ? null : loadPct} /></div>
      {lost ? <div className="fault"><strong>{assignment}</strong><p>{t("card.lostHint")}</p></div> : <>
        <dl>
          {metric(t("card.temp"), tempC, "°C", 0, (tempC ?? 0) >= 80)}
          {metric(t("card.power"), card.powerW, "W")}
          {metric(t("card.load"), loadPct, "%")}
          {metric(t("card.voltage"), card.voltageV, "V", 2)}
          {metric(t("card.fan"), fanRpm, t("card.rpm"), 0, still)}
          {paint && !rate ? <div><dt className="hidden">{t("card.painting")}</dt><dd>{paint.step ? `${paint.step}/${paint.steps}` : t("card.reads")}</dd></div>
            : reads && !rate ? <div><dt className="hidden">{t("machine.reads")}</dt><dd>{t("card.reads")}</dd></div>
              : metric(t("machine.speed"), unavailable ? null : rate, t("card.tps"), 1)}
        </dl>
        <footer>
          {still && <strong role="alert">{t("card.still")}</strong>}
          <div className="memory"><b>VRAM</b><span>{memory}</span></div>
          <div className="meter" title={total != null && used != null ? t("card.free", { gb: n((total - used) / 1024, 1) }) : n(null)}>
            <i style={{ width: share(used ?? 0) }} />
            {preview && <em style={{ width: share(preview.miB) }} />}
          </div>
          <p title={blocks.map((b) => `${b.name} · ${n(b.miB / 1024, 1)} GB`).join("\n")}>{assignment}</p>
        </footer>
      </>}
    </article>
  );
}
