// The overview on a phone: the models on top, below them one row for each card. The
// cable runs down the left edge and shows which cards hold which model.
import { lazy, Suspense, useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import { Icon } from "../lib/icons";
import { ask, nameOf, server, unload } from "../lib/server";
import { useExternals } from "../lib/externals";
import { atWork, type Fleet } from "../lib/fleet";
import { useNumber, useText } from "../lib/settings";
import { useStore } from "../lib/store";
import type { Card } from "../lib/types";
import { ExternalPlates } from "../machine/ExternalPlates";
import { fanStill } from "../machine/GraphicsCard";
import { LoadingHead } from "../machine/LoadingHead";
import { blocksOn, layersOf, toneOf } from "../machine/MachinePanel";
import { PainterHead } from "../machine/Painter";
import { HOT } from "../nav/Navigation";
import { doingOf, troubleOf } from "./cards";
import { drawLane, lanesOf, PITCH, widthOf, type Strip } from "./lanes";
import { LoadSheet, waiting } from "./LoadSheet";

const HistoryPanel = lazy(() => import("../panels/HistoryPanel"));
const RatesPanel = lazy(() => import("../panels/RatesPanel"));

function Row({ card, number, state }: { card: Card; number: number; state: Fleet }) {
  const t = useText();
  const n = useNumber();
  const blocks = card.lost ? [] : blocksOn(card.id, state);
  const trouble = troubleOf(card);
  const doing = doingOf(card, state, blocks);
  const total = card.vramTotalMiB;
  const silent = !blocks.length && [card.tempC, card.loadPct, card.powerW, card.fanRpm, card.vramUsedMiB].every((v) => v === null);
  // A value that is missing is a dash, its name is read out in any case.
  const value = (label: string, v: number | null, unit: string, bad = false) => <div data-bad={bad}><dt>{label}</dt><dd>{v === null ? "–" : <>{n(v)}<small>{unit}</small></>}</dd></div>;
  return (
    <li className="card" data-row={card.id} data-lost={card.lost} data-away={card.away} data-work={doing?.tone === "work"}>
      <header>
        <b className="number">{number}</b>
        <h3>{card.name}{card.place && <small>{t("phone.at", { place: card.place })}</small>}</h3>
        {trouble && <span className="word" data-tone={trouble.tone}>{t(trouble.key)}</span>}
        {doing && <span className="word" data-tone={doing.tone}>{t(doing.key)}</span>}
      </header>
      {card.lost ? <p className="muted">{t("card.lostHint")}</p> : !silent && <>
        <div className="vram" aria-hidden="true">{blocks.map((b) => <i key={b.modelId} className="block" data-tone={b.tone} data-work={b.work} style={{ width: total ? `${(b.miB / total) * 100}%` : 0, "--layers": b.layers } as CSSProperties} />)}</div>
        <p className="holds">
          {blocks.map((b) => <span key={b.modelId} data-tone={b.tone} data-work={b.work}><i /><em>{b.name}</em>{!state.painters.some((p) => p.id === b.modelId) && <b>{t(b.layers === 1 ? "card.layer" : "card.layers", { n: b.layers })}</b>}</span>)}
          <span className="gb">{total !== null && card.vramUsedMiB !== null ? t("phone.gb", { used: n(card.vramUsedMiB / 1024, 1), total: n(total / 1024) }) : t("phone.noMemory")}</span>
        </p>
        <dl>
          {value(t("card.temp"), card.tempC, "°C", (card.tempC ?? 0) >= HOT)}
          {value(t("card.load"), card.loadPct, "%")}
          {value(t("card.power"), card.powerW, "W")}
          {value(t("card.fan"), card.fanRpm, t("card.rpm"), fanStill(card))}
        </dl>
      </>}
    </li>
  );
}

/** The cables, drawn anew when the distribution or the size changes. */
function Cables({ strips, cards, children }: { strips: Strip[]; cards: string[]; children: React.ReactNode }) {
  const box = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState("");
  const [drawn, setDrawn] = useState<{ id: string; tone: number; work: boolean; even: string; odd: string; plugs: { x: number; y: number; height: number }[] }[]>([]);
  const lanes = lanesOf(strips, cards);
  const width = widthOf(lanes);
  const signature = JSON.stringify([strips.map((s) => ({ ...s, shares: s.shares.map((x) => [x.cardId, Math.round(x.miB)]) })), cards, size]);
  useLayoutEffect(() => {
    const observer = new ResizeObserver(([e]) => setSize(`${Math.round(e!.contentRect.width)}x${Math.round(e!.contentRect.height)}`));
    observer.observe(box.current!);
    return () => observer.disconnect();
  }, []);
  useLayoutEffect(() => {
    const root = box.current!;
    const origin = root.getBoundingClientRect();
    /** The middle of the first line of a plate, at its left edge. */
    const at = (name: string, id: string) => {
      const r = root.querySelector(`[data-${name}="${CSS.escape(id)}"]`)?.getBoundingClientRect();
      return r && { x: r.left - origin.left, y: r.top - origin.top + Math.min(30, r.height / 2) };
    };
    setDrawn(lanes.flatMap((l) => {
      const head = at("head", l.id);
      if (!head || !l.strands) return [];
      const ends = [{ at: head, count: l.strands }, ...l.stops.map((s) => ({ at: at("row", s.cardId), count: s.count }))];
      return [{ ...l, ...drawLane(l, head, (id) => at("row", id)), plugs: ends.flatMap((e) => (e.at ? [{ x: e.at.x, y: e.at.y, height: e.count * PITCH + 5 }] : [])) }];
    }));
  }, [signature]); // eslint-disable-line
  return (
    <div className="stage" ref={box} style={{ "--cable": `${width ? Math.ceil(width) + 12 : 0}px` } as CSSProperties}>
      <svg className="cables" aria-hidden="true">{drawn.map((c) => <g key={c.id} data-tone={c.tone} data-work={c.work}><path d={c.even} /><path className="odd" d={c.odd} />{c.plugs.map((p, i) => <rect key={i} x={p.x - 5} y={p.y - p.height / 2} width={6} height={p.height} rx={1.5} />)}</g>)}</svg>
      {children}
    </div>
  );
}

function Curves() {
  const t = useText();
  const [open, setOpen] = useState(false);
  return (
    <details className="curves" onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>{t("phone.curves")}</summary>
      {open && <Suspense fallback={null}><RatesPanel /><HistoryPanel /></Suspense>}
    </details>
  );
}

export default function PhoneOverview() {
  const t = useText();
  const n = useNumber();
  const state = useStore(server, (s) => s.state)!;
  const simulated = useStore(server, (s) => s.info?.simulated);
  const power = useStore(server, (s) => s.samples.at(-1)?.[1] ?? null);
  const externals = useExternals();
  const [loading, setLoading] = useState(false);
  const { cards, cpuPct, ramUsedMiB, ramTotalMiB, name } = state.machine;
  const jobs = state.jobs.filter((j) => j.kind === "load");
  const painting = state.painters.filter((p) => p.paint);
  const strips: Strip[] = [
    ...state.loaded.map((l) => ({ id: l.modelId, tone: toneOf(state, l.modelId), work: !!atWork(l), shares: l.shares })),
    ...jobs.filter((j) => !j.error).map((j) => ({ id: j.modelId, tone: toneOf(state, j.modelId), work: true, shares: j.shares })),
    // The size of a picture on the card changes all the time, its cable does not.
    ...painting.map((p) => ({ id: p.id, tone: toneOf(state, p.id), work: true, shares: p.paint!.shares.map((s) => ({ ...s, miB: 1 })) })),
  ];
  const work = strips.some((s) => s.work);
  const can = waiting(state).length > 0;
  return (
    <div className="phone">
      {simulated && <p className="simulated mark">{t("simulation.mark")}</p>}
      <header className="machine-head" data-work={work}><h1>{name || t("nav.overview")}</h1><p><i className="lamp" />{t(work ? "machine.works" : "machine.rests")}{power !== null && `, ${n(power)} W`}</p></header>
      <Cables strips={strips} cards={cards.map((c) => c.id)}>
        {state.loaded.map((l) => (
          <article key={l.modelId} className="head" data-head={l.modelId} data-tone={toneOf(state, l.modelId)} data-work={atWork(l)}>
            <h2>{nameOf(state, l.modelId)}</h2>
            <p className="speed">{l.tokensPerSecond === null ? <span>{t(l.working ? "machine.reads" : "machine.ready")}</span> : <><b>{n(l.tokensPerSecond, 1)}</b><span>{t("card.tps")}</span></>}</p>
            {!l.shares.length && <p className="muted">{t("rates.onProcessor")}</p>}
            <div className="actions"><button onClick={() => void ask(l.modelId)}><Icon name="play" />{t("machine.ask")}</button><button onClick={() => void unload(l.modelId)}><Icon name="eject" />{t("machine.unload")}</button></div>
          </article>
        ))}
        {jobs.map((j) => <div key={j.id} data-head={j.modelId}><LoadingHead job={j} state={state} tone={toneOf(state, j.modelId)} layers={layersOf(state, j.modelId)} /></div>)}
        {painting.map((p) => <div key={p.id} data-head={p.id}><PainterHead painter={p} state={state} tone={toneOf(state, p.id)} layers={layersOf(state, p.id)} /></div>)}
        {!cards.length && <div className="empty"><h2>{t("machine.noCards")}</h2><p>{t("machine.noCardsHint")}</p></div>}
        {!strips.length && cards.length > 0 && <p className="muted">{t(can ? "phone.idle" : "machine.noModels")}</p>}
        {can && <button className={strips.length ? "load" : "load accent"} aria-haspopup="dialog" onClick={() => setLoading(true)}><Icon name="load" />{t("chat.toMachine")}</button>}
        {cards.length > 0 && <ol className="card-list" aria-label={t("here.title")}>{cards.map((c, i) => <Row key={c.id} card={c} number={i + 1} state={state} />)}</ol>}
      </Cables>
      <div className="board">
        <span>{t("machine.cpu")} {cpuPct === null ? n(null) : `${n(cpuPct)} %`}</span><i><i style={{ transform: `scaleX(${((cpuPct ?? 0) / 100).toFixed(2)})` }} /></i>
        <span>{t("machine.ram", { used: n(ramUsedMiB / 1024, 1), total: n(ramTotalMiB / 1024, 1) })}</span><i><i style={{ transform: `scaleX(${(ramTotalMiB ? ramUsedMiB / ramTotalMiB : 0).toFixed(3)})` }} /></i>
      </div>
      {state.painters.filter((p) => !p.paint).map((p) => <PainterHead key={p.id} painter={p} state={state} tone={0} layers={16} />)}
      {externals.length > 0 && <ExternalPlates list={externals} />}
      <Curves />
      {loading && <LoadSheet state={state} onClose={() => setLoading(false)} />}
    </div>
  );
}
