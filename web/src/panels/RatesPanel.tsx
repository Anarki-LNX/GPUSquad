// Tokens per second: in total, per model or per card, now and as curves.
import { useEffect, useRef, useState } from "react";
import uPlot from "uplot";
import "uplot/dist/uPlot.min.css";
import { nameOf, server, type Rate } from "../lib/server";
import { settings, useNumber, useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { atWork, type Fleet } from "../lib/fleet";
import { hover } from "../lib/hover";
import { usePainterText } from "../machine/Painter";

type By = "total" | "model" | "card";
/** tone is the shade of the model, the same as at its cable. */
interface Row { gone?: boolean; tone: number; id: string; name: string; note: string; now: number; read: (r: Rate) => number | null }

const total = (r: Rate) => Object.values(r.models).reduce((a, b) => a + b, 0);

/** The rows of the panel. A card has the speed of all models that use it. */
export function rowsOf(state: Fleet, by: By, t: ReturnType<typeof useText>): Row[] {
  const number = (id: string) => state.machine.cards.findIndex((c) => c.id === id) + 1;
  const list = (cards: number[]) => cards.join(", ");
  const speed = (id: string) => state.loaded.find((l) => l.modelId === id)?.tokensPerSecond ?? 0;
  if (by === "total") return [{ tone: 0, id: "total", name: t("rates.all"), note: t("rates.models", { n: state.loaded.length }), now: state.loaded.reduce((a, l) => a + (l.tokensPerSecond ?? 0), 0), read: total }];
  if (by === "model") return state.loaded.map((l, i) => ({
    tone: i % 3, id: l.modelId, name: nameOf(state, l.modelId), now: speed(l.modelId), read: (r) => r.models[l.modelId] ?? null,
    note: l.shares.length ? t(l.shares.length === 1 ? "rates.onCard" : "rates.onCards", { cards: list(l.shares.map((s) => number(s.cardId))) }) : t("rates.onProcessor"),
  }));
  return state.machine.cards.map((c) => {
    const here = state.loaded.filter((l) => l.shares.some((s) => s.cardId === c.id)).map((l) => l.modelId);
    return { tone: Math.max(0, state.loaded.findIndex((l) => l.modelId === here[0])) % 3, id: c.id, name: t("rates.cardName", { n: number(c.id) }), note: c.lost ? t("card.lost") : c.away ? t("machine.away") : here.map((id) => nameOf(state, id)).join(", ") || t("rates.free"),
      now: here.reduce((a, id) => a + speed(id), 0), read: (r) => here.reduce((a, id) => a + (r.models[id] ?? 0), 0) };
  });
}

/** Clearly different colours for the curves. A model keeps its colour. */
const colors = ["--term-orange", "--term-cyan", "--term-magenta", "--term-green", "--term-yellow", "--term-blue", "--term-red"];
const given = new Map<string, number>();
const colorOf = (id: string) => {
  if (!given.has(id)) given.set(id, given.size);
  return colors[given.get(id)! % colors.length]!;
};

/** A label without its unit, which stands at the value. */
const plain = (label: string) => label.replace(/ \(.*\)$/, "");

interface Line { id: string; name: string; color: string; read: (r: Rate) => number | null; sum?: boolean }

/** What the chart draws: every model that has worked in this time, also one that is unloaded by now. */
function linesOf(state: Fleet, rates: Rate[], rows: Row[], by: By, t: ReturnType<typeof useText>): Line[] {
  if (by === "card") return rows.map((r) => ({ id: r.id, name: r.name, color: colorOf(`card ${r.id}`), read: r.read }));
  const worked = new Set(rates.flatMap((r) => Object.keys(r.models).filter((id) => r.models[id]! > 0)));
  const ids = [...new Set([...state.loaded.map((l) => l.modelId), ...worked])].filter((id) => by === "model" || worked.has(id) || worked.size === 0);
  const lines: Line[] = ids.map((id) => ({ id, name: nameOf(state, id), color: colorOf(id), read: (r) => r.models[id] ?? null }));
  return by === "total" && worked.size > 1 ? [...lines, { id: "total", name: t("rates.all"), color: "--text", read: total, sum: true }] : lines;
}

function Chart({ rows }: { rows: Line[] }) {
  const t = useText();
  const n = useNumber();
  const box = useRef<HTMLDivElement>(null);
  const latest = useRef(rows);
  latest.current = rows;
  const theme = useStore(settings, (s) => s.theme);
  const lang = useStore(settings, (s) => s.lang);
  const ids = rows.map((r) => `${r.id} ${r.color}`).join("\n"); // a new chart only for other curves
  useEffect(() => {
    const el = box.current!;
    const css = getComputedStyle(el);
    const c = (name: string) => css.getPropertyValue(name).trim();
    const axis = { stroke: c("--muted"), grid: { stroke: c("--line"), width: 1 }, ticks: { show: false }, font: "11px 'Mona Sans Variable'" };
    const data = (): uPlot.AlignedData => {
      const rates = server.get().rates;
      return [rates.map((r) => r.time), ...latest.current.map((row) => rates.map(row.read))] as uPlot.AlignedData;
    };
    const plot = new uPlot({
      width: Math.max(el.clientWidth, 50), height: Math.max(el.clientHeight, 40), legend: { show: false },
      ...hover((i) => {
        const { rates, samples } = server.get();
        const at = rates[i];
        if (!at) return { title: "", lines: [] };
        const machine = samples.find((s) => s[0] === at.time);
        return { title: new Date(at.time * 1000).toLocaleTimeString(lang), lines: [
          ...latest.current.map((l) => ({ name: l.name, value: `${n(l.read(at) ?? 0, 1)} ${t("card.tps")}`, color: c(l.color) })),
          ...(machine ? [{ name: plain(t("history.power")), value: `${n(machine[1])} W` }, { name: plain(t("history.temp")), value: `${n(machine[2])} °C` }] : []),
        ] };
      }),
      scales: { y: { range: (_u, _min, top) => [0, Math.max(10, (top ?? 0) * 1.15)] } },
      axes: [{ ...axis, size: 20, space: 100, values: (_u, v) => v.map((x) => new Date(x * 1000).toLocaleTimeString(lang)) }, { ...axis, size: 34, space: 28 }],
      series: [{}, ...latest.current.map((row) => ({ stroke: c(row.color), width: row.sum ? 1 : 2, ...(row.sum ? { dash: [5, 5] } : {}), points: { show: false } }))],
    }, data(), el);
    let visible = true;
    const draw = () => visible && !document.hidden && plot.setData(data());
    const unsubscribe = server.subscribe(draw);
    const resize = new ResizeObserver(() => el.clientWidth > 50 && plot.setSize({ width: el.clientWidth, height: Math.max(el.clientHeight, 40) }));
    resize.observe(el);
    const seen = new IntersectionObserver(([e]) => { visible = e!.isIntersecting; draw(); });
    seen.observe(el);
    return () => { unsubscribe(); resize.disconnect(); seen.disconnect(); plot.destroy(); };
  }, [ids, theme, lang]);
  return <div ref={box} className="curve" />;
}

export default function RatesPanel() {
  const t = useText();
  const n = useNumber();
  const state = useStore(server, (s) => s.state)!;
  const [by, setBy] = useState<By>(() => (localStorage.getItem("rates-by") as By | null) ?? "model");
  const rates = useStore(server, (s) => s.rates);
  const rows = rowsOf(state, by, t);
  const lines = linesOf(state, rates, rows, by, t);
  if (by === "model") for (const l of lines) if (!rows.some((r) => r.id === l.id)) rows.push({ gone: true, tone: 0, id: l.id, name: l.name, note: t("rates.gone"), now: 0, read: l.read });
  const colored = lines.length > 1;
  const mark = (id: string) => { const line = lines.find((l) => l.id === id); return colored && line ? <i className="mark" style={{ background: `var(${line.color})` }} /> : null; };
  const top = Math.max(1, ...rows.map((r) => r.now));
  const painterText = usePainterText(state);
  const reading = state.loaded.filter((l) => atWork(l) && l.tokensPerSecond === null);
  return (
    <section className="rates" aria-label={t("panel.rates")}>
      <div className="now">
        <div className="switch" role="group" aria-label={t("rates.by")}>
          {(["total", "model", "card"] as const).map((b) => <button key={b} aria-pressed={b === by} onClick={() => { setBy(b); localStorage.setItem("rates-by", b); }}>{t(`rates.${b}`)}</button>)}
        </div>
        <ul data-big={by === "total"} data-many={rows.length > 3}>{rows.map((r) => (
          <li key={r.id} data-tone={r.tone} data-work={r.now > 0}>
            <div><b>{mark(r.id)}{r.name}</b><small>{r.note}</small></div>
            <i><i style={{ transform: `scaleX(${(r.now / top).toFixed(3)})` }} /></i>
            <strong>{n(r.now, 1)}</strong>
          </li>
        ))}</ul>
        {by === "total" && colored && <p className="legend">{lines.filter((l) => !l.sum).map((l) => <span key={l.id}>{mark(l.id)}{l.name}</span>)}</p>}
        {reading.map((l) => <p key={l.modelId} className="doing"><i className="dot" data-tone="work" />{nameOf(state, l.modelId)}: {t("machine.reads")}</p>)}
        {state.painters.map((p) => p.paint && <p key={p.id} className="doing"><i className="dot" data-tone="work" />{p.name}: {painterText(p)}</p>)}
        {!rows.length && <p className="muted">{t("rates.none")}</p>}
        {by === "card" && state.loaded.some((l) => l.shares.length > 1) && <p className="muted hint">{t("rates.shared")}</p>}
      </div>
      {rows.length > 0 && <Chart rows={lines} />}
    </section>
  );
}
