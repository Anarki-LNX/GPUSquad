// A graphics card seen at an angle, modelled after a real one:
// matt grooved shell, thirteen broad blades in front of the cooling fins, metal
// bracket. A display takes the place of the front fan and shows what the card
// reports. The fan only turns while the card works, as fast as it says.
import { useNumber, useText } from "../lib/settings";
import type { Card, Paint, Share } from "../lib/types";

export interface Block { tone: number; modelId: string; name: string; miB: number; layers: number; loading: boolean; work: boolean }

const blades = Array.from({ length: 13 }, (_, i) => ((i * 360) / 13).toFixed(2));

function Fan({ rpm, turning, number }: { rpm: number | null | undefined; turning: boolean; number: number }) {
  // One turn on the screen is ten turns of the fan, otherwise the eye sees nothing.
  const seconds = rpm ? Math.min(Math.max(600 / rpm, 0.18), 3) : 0;
  return (
    <span className="fan">
      <svg className="rotor" viewBox="-50 -50 100 100" aria-hidden="true" style={turning && seconds ? { animationDuration: `${seconds.toFixed(2)}s` } : { animation: "none" }}>
        {blades.map((a) => <g key={a} transform={`rotate(${a})`}><path d="M-4 -14L-11 -46A47.5 47.5 0 0 1 9.4 -46.6L4.6 -14Z" /><path className="fold" d="M4.6 -14L9.4 -46.6L6 -47.1L2.6 -14Z" /></g>)}
      </svg>
      <svg className="hub" viewBox="-20 -20 40 40" aria-hidden="true"><circle r="17.5" /><circle className="ring" r="14.6" strokeDasharray="21 3 9 4" /><circle className="ring" r="12" strokeDasharray="6 5 17 4" /><path className="ring" d="M-14.6 4H-10L-8 7M14.6 -4H10L8 -7M4 14.6V11" /></svg>
      <b>{number}</b>
    </span>
  );
}

/** The shell with chamfered corners, raised plates and grooves. */
const Shell = () => (
  <svg className="shell" viewBox="0 0 320 214" preserveAspectRatio="none" aria-hidden="true">
    <path className="body" d="M8 0H300L320 24V120L310 134V194L292 214H18L0 196V96L8 84Z" />
    <path className="plate" d="M176 0H206L198 40L176 58ZM176 214H206L198 174L176 156Z" />
    <path className="rough" d="M181 6H199L193 38L181 48ZM181 208H199L193 176L181 166Z" />
    <path className="plate" d="M252 0H276L272 13H256ZM252 214H276L272 201H256Z" />
    <path className="groove" d="M292 6L313 30V62L303 52V34L286 14M310 140V188L290 208M303 150V182L288 199M12 8H60L70 16H150M12 206H60L70 198H150M6 100V190L18 204" />
    <path className="shine" d="M8 0H300L320 24" />
  </svg>
);

/** Cards stop their fans when they are cool. A hot one with a still fan is in trouble. */
export const fanStill = (card: Card) => card.fanRpm === 0 && (card.tempC ?? 0) >= 65;

export interface CardProps { card: Card; number: number; blocks: Block[]; rate: number; preview?: Share; layers?: number; verdict?: string; paint?: Paint; reads?: boolean; fills?: boolean }

export function GraphicsCard({ card, number, blocks, rate, preview, layers, verdict, paint, reads, fills }: CardProps) {
  const t = useText();
  const n = useNumber();
  // The cards of one model take turns; all of them count as working.
  const work = (card.loadPct ?? 0) > 5 || blocks.some((b) => b.work);
  const total = card.vramTotalMiB;
  const still = fanStill(card);
  const value = (label: string, v: number | null | undefined, unit: string, digits = 0, className = "") => (
    <div className={className} title={label}><dt>{label}</dt>{v == null ? <dd className="none" title={card.away ? t("machine.away") : card.asleep ? t("card.asleep") : n(v)}>–</dd> : <dd>{n(v, digits)}<small>{unit}</small></dd>}</div>
  );
  const part = (miB: number, count: number) => ({ width: total ? `${(miB / total) * 100}%` : 0, "--layers": count }) as React.CSSProperties;
  return (
    <article className="gpu" data-card={card.id} {...(card.lost ? {} : { "data-drop": card.id })} data-lost={card.lost} data-away={card.away} data-work={work} data-verdict={verdict} data-tone={blocks[0]?.tone ?? 0} style={{ "--load": (card.loadPct ?? 0) / 100 } as React.CSSProperties}>
      <div className="lid"><b>{card.name}{card.place && ` · ${card.place}`}</b><i className="socket" data-socket={card.id} /></div>
      <i className="end"><i /><i /><i /></i>
      <div className="front">
        <Shell />
        <div className="lcd">
          {card.lost ? <><strong>{t("card.lost")}</strong><p>{t("card.lostHint")}</p></> : <>
            <dl>
              {paint && !rate ? <div className="wide" title={t("card.painting")}><dt>{t("card.painting")}</dt><dd>{paint.step ? <>{n(paint.step)}<small>{t("card.steps", { of: paint.steps })}</small></> : <>{t("card.reads")}<small /></>}</dd></div>
                : reads && !rate ? <div className="wide" title={t("machine.reads")}><dt>{t("machine.reads")}</dt><dd>{t("card.reads")}<small /></dd></div>
                  : value(t("machine.speed"), rate, t("card.tps"), 1, "wide")}
              {value(t("card.temp"), card.tempC, "°C", 0, "warm")}
              {value(t("card.power"), card.powerW, "W")}
              {value(t("card.load"), card.loadPct, "%")}
              {value(t("card.voltage"), card.voltageV, "V", 2)}
              {value(t("card.fan"), card.fanRpm, t("card.rpm"), 0, still ? "alarm" : "")}
            </dl>
            <div className="vram" title={total !== null && card.vramUsedMiB !== null ? t("card.free", { gb: n((total - card.vramUsedMiB) / 1024, 1) }) : n(null)}>
              {blocks.map((b) => <i key={b.modelId} className="block" data-tone={b.tone} data-work={b.work} style={part(b.miB, b.layers)} />)}
              {preview && <i className="block preview" style={part(preview.miB, layers ?? 1)} />}
            </div>
            <p>{card.away ? t("machine.away") : card.asleep ? t("card.asleep") : preview ? t("card.layers", { n: layers ?? 0 }) : blocks.map((b) => b.name).join(", ") || t(fills ? "card.fills" : card.reserved ? "painter.kept" : "card.idle")}
              <span className={still ? "alarm" : undefined}>{still ? t("card.still") : card.vramUsedMiB !== null && total !== null ? t("card.vram", { used: n(card.vramUsedMiB / 1024, 1), total: n(total / 1024) }) : n(null)}</span></p>
          </>}
        </div>
        <Fan rpm={card.fanRpm} turning={work} number={number} />
      </div>
      <i className="contacts" />
    </article>
  );
}
