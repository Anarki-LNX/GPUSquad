// Curves of the last ten minutes, drawn on a canvas so that they cost little.
import { useEffect, useRef } from "react";
import uPlot from "uplot";
import "uplot/dist/uPlot.min.css";
import { hover } from "../lib/hover";
import { server } from "../lib/server";
import { settings, useNumber, useText } from "../lib/settings";
import { useStore } from "../lib/store";

const curves = [{ key: "history.power", unit: "W", index: 1, color: "--work", max: 100 }, { key: "history.temp", unit: "°C", index: 2, color: "--warn", max: 60 }, { key: "history.load", unit: "%", index: 3, color: "--idle", max: 100 }] as const;

function Curve({ index, color, max, label, unit }: { index: 1 | 2 | 3; color: string; max: number; label: string; unit: string }) {
  const box = useRef<HTMLDivElement>(null);
  const theme = useStore(settings, (s) => s.theme);
  const n = useNumber();
  const latest = useStore(server, (s) => s.samples.at(-1)?.[index]);
  useEffect(() => {
    const el = box.current!;
    const css = getComputedStyle(document.documentElement);
    const c = (name: string) => css.getPropertyValue(name).trim();
    const axis = { stroke: c("--muted"), grid: { stroke: c("--line"), width: 1 }, ticks: { show: false }, font: "11px 'Mona Sans Variable'" };
    const data = (): uPlot.AlignedData => {
      const s = server.get().samples;
      return [s.map((p) => p[0]), s.map((p) => p[index])];
    };
    const plot = new uPlot({
      width: Math.max(el.clientWidth, 50), height: Math.max(el.clientHeight, 40), legend: { show: false },
      ...hover((i) => {
        const at = server.get().samples[i];
        return at ? { title: new Date(at[0] * 1000).toLocaleTimeString(), lines: [{ name: label.replace(/ \(.*\)$/, ""), value: `${n(at[index])} ${unit}`, color: c(color) }] } : { title: "", lines: [] };
      }),
      scales: { y: { range: (_u, _min, top) => [0, Math.max(max, (top ?? 0) * 1.1)] } },
      axes: [{ ...axis, size: 20, space: 90, values: (_u, v) => v.map((x) => new Date(x * 1000).toLocaleTimeString()) }, { ...axis, size: 34, space: 26 }],
      series: [{}, { stroke: c(color), width: 1.75, points: { show: false } }],
    }, data(), el);
    let visible = true;
    const draw = () => visible && !document.hidden && plot.setData(data());
    const unsubscribe = server.subscribe(draw);
    const resize = new ResizeObserver(() => el.clientWidth > 50 && plot.setSize({ width: el.clientWidth, height: Math.max(el.clientHeight, 40) }));
    resize.observe(el);
    const seen = new IntersectionObserver(([e]) => { visible = e!.isIntersecting; draw(); });
    seen.observe(el);
    return () => { unsubscribe(); resize.disconnect(); seen.disconnect(); plot.destroy(); };
  }, [index, color, max, theme, label, unit]); // eslint-disable-line
  return <figure><figcaption>{label} <b>{n(latest)}</b></figcaption><div ref={box} className="curve" /></figure>;
}

export default function HistoryPanel() {
  const t = useText();
  return <section className="history">{curves.map((c) => <Curve key={c.key} index={c.index} color={c.color} max={c.max} unit={c.unit} label={t(c.key)} />)}</section>;
}
