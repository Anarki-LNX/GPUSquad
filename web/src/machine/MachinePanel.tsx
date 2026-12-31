// The stage: loaded models on top, the cards below, in between ribbon cables with
// one strand per layer. Orange means work, blue means idle.
import { useLayoutEffect, useRef, useState } from "react";
import { Icon } from "../lib/icons";
import { ask, nameOf, planFor, server, unload } from "../lib/server";
import { useNumber, useLayoutName, useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { atWork, type Fleet } from "../lib/fleet";
import type { ServerState, Share } from "../lib/types";
import { drag } from "../models/drag";
import { peek, platesInRow, SpareModels } from "../models/ModelParts";
import { OrbitCard } from "./OrbitCard";
import { SquadCard } from "./SquadCard";
import { GraphicsCard, type Block } from "./GraphicsCard";
import { useExternals } from "../lib/externals";
import { ExternalPlates } from "./ExternalPlates";
import { LoadingHead } from "./LoadingHead";
import { PainterHead } from "./Painter";
import { comb, hanging, intoSocket, layersPerShare, RISE, SLOPE } from "./cable";

interface Placed { id: string; shares: Share[]; work: boolean; loading: boolean; idea?: boolean }

/** The housing at the end of a cable, with latch and strain relief. x and y are
 * the middle of the socket; the lower part disappears in it. */
function Connector({ x, y, width }: { x: number; y: number; width: number }) {
  const w = width + 10;
  return (
    <g className="connector" transform={`translate(${x.toFixed(1)} ${y.toFixed(1)}) skewY(${((Math.atan(SLOPE) * 180) / Math.PI).toFixed(2)})`}>
      <path className="top" d={`M${-w / 2} -18l7 -5h${w}l-7 5z`} /><path className="side" d={`M${w / 2} -18l7 -5v23l-7 5z`} />
      <rect className="body" x={-w / 2} y={-18} width={w} height={23} rx={1.5} />
      <rect className="band" x={-w / 2} y={-18} width={w} height={3} /><rect className="latch" x={-Math.min(8, w / 4)} y={-11} width={Math.min(16, w / 2)} height={9} rx={1.5} />
    </g>
  );
}

/** Every model has its own shade, the same at head, cable and card. */
export const toneOf = (state: ServerState & Partial<Fleet>, id: string) => [...state.loaded.map((l) => l.modelId), ...state.jobs.filter((j) => j.kind === "load").map((j) => j.modelId), ...(state.painters ?? []).map((p) => p.id)].indexOf(id) % 3;

export const layersOf = (state: ServerState & Partial<Fleet>, id: string) => state.painters?.some((p) => p.id === id) ? 16 : state.models.find((m) => m.id === id)?.layers || 1;

/** Which parts of which models lie on a card. While loading, cards fill in order. */
export function blocksOn(cardId: string, state: ServerState & Partial<Fleet>): Block[] {
  const blocks: Block[] = [];
  for (const l of state.loaded) {
    const split = layersPerShare(l.shares, layersOf(state, l.modelId));
    l.shares.forEach((s, i) => s.cardId === cardId && blocks.push({ tone: toneOf(state, l.modelId), modelId: l.modelId, name: nameOf(state, l.modelId), miB: s.miB, layers: split[i]!, loading: false, work: atWork(l) }));
  }
  for (const p of state.painters ?? []) for (const s of p.paint?.shares ?? []) if (s.cardId === cardId) blocks.push({ tone: toneOf(state, p.id), modelId: p.id, name: p.name, miB: s.miB, layers: 16, loading: false, work: true });
  for (const job of state.jobs) {
    if (job.kind !== "load" || job.error) continue;
    const split = layersPerShare(job.shares, layersOf(state, job.modelId));
    let left = job.done;
    // The engine fills cards of other computers first, see Load in internal/host.
    const far = (id: string) => (state.machine.cards.find((c) => c.id === id)?.net ? 0 : 1);
    const order = job.shares.map((s, i) => ({ s, i })).sort((a, b) => far(a.s.cardId) - far(b.s.cardId));
    order.forEach(({ s, i }) => {
      const part = Math.min(left, s.miB);
      left -= part;
      if (s.cardId === cardId && part > 0) blocks.push({ tone: toneOf(state, job.modelId), modelId: job.modelId, name: nameOf(state, job.modelId), miB: part, layers: Math.max(1, Math.round((split[i]! * part) / s.miB)), loading: true, work: true });
    });
  }
  return blocks;
}

/** Machine with models, cables and cards. */
export function MachinePanel() {
  const t = useText();
  const n = useNumber();
  const layout = useLayoutName();
  const classic = layout === "classic";
  const CardView = { classic: GraphicsCard, squad: SquadCard, orbit: OrbitCard }[layout];
  const state = useStore(server, (s) => s.state)!;
  const dragging = useStore(drag, (d) => d);
  const box = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState("");
  const [cables, setCables] = useState<{ key: string; even: string; odd: string; work: boolean; idea: boolean; tone: number; plugs: { x: number; y: number; width: number }[] }[]>([]);
  const { cards, cpuName, cpuPct, ramUsedMiB, ramTotalMiB } = state.machine;
  const row = cards.length > 8 ? Math.ceil(cards.length / 2) : cards.length;
  const externals = useExternals();
  const plan = dragging.modelId && dragging.over !== null ? planFor(state, dragging.modelId, dragging.over) : undefined;
  const jobs = state.jobs.filter((j) => j.kind === "load");
  const placed: Placed[] = [
    ...state.loaded.map((l) => ({ id: l.modelId, shares: l.shares, work: atWork(l), loading: false })),
    ...jobs.filter((j) => !j.error).map((j) => ({ id: j.modelId, shares: j.shares, work: false, loading: true })),
    // The size of a picture on the card changes all the time, its cable does not.
    ...state.painters.flatMap((p) => (p.paint ? [{ id: p.id, shares: p.paint.shares.map((s) => ({ ...s, miB: 1 })), work: true, loading: false }] : [])),
  ];
  // Resting on a waiting model shows where its layers would go.
  const looking = useStore(peek, (p) => p.modelId);
  const idea = looking && !dragging.modelId && !placed.some((p) => p.id === looking) ? planFor(state, looking, "") : undefined;
  const proposal = plan ?? (classic ? undefined : idea);
  const planLayers = proposal ? layersPerShare(proposal.shares, layersOf(state, proposal.modelId)) : [];
  if (idea?.shares.length) placed.push({ id: idea.modelId, shares: idea.shares, work: false, loading: false, idea: true });
  // Cables only change with the distribution, the activity or the size of the panel.
  const signature = !classic ? "" : JSON.stringify([placed, cards.length, size, state.models.length, externals.length]);

  useLayoutEffect(() => {
    const observer = new ResizeObserver(([e]) => setSize(`${Math.round(e!.contentRect.width)}x${Math.round(e!.contentRect.height)}`));
    observer.observe(box.current!);
    return () => observer.disconnect();
  }, []);

  useLayoutEffect(() => {
    if (!classic) return;
    const root = box.current!;
    const origin = root.getBoundingClientRect();
    const at = (el: Element | null) => {
      const r = el?.getBoundingClientRect();
      return r && { x: r.left - origin.left + root.scrollLeft + r.width / 2, top: r.top - origin.top + root.scrollTop, bottom: r.bottom - origin.top + root.scrollTop, width: r.width };
    };
    const splits = placed.map((p) => layersPerShare(p.shares, layersOf(state, p.id)));
    // Several models on one card share its socket, side by side.
    const perCard = new Map<string, number>();
    placed.forEach((p, k) => p.shares.forEach((s, i) => perCard.set(s.cardId, (perCard.get(s.cardId) ?? 0) + (p.idea ? 0 : splits[k]![i]!))));
    const taken = new Map<string, number>();
    const next: typeof cables = [];
    placed.forEach((p, k) => {
      const plug = at(root.querySelector(`[data-plug="${CSS.escape(p.id)}"]`));
      if (!plug) return;
      const from = comb(plug.x, plug.bottom, splits[k]!.reduce((a, b) => a + b, 0), plug.width - (p.idea ? 0 : 14));
      let used = 0;
      const lines: string[] = [];
      const plugs: { x: number; y: number; width: number }[] = [];
      p.shares.forEach((s, i) => {
        const count = splits[k]![i]!;
        const socket = at(root.querySelector(`[data-socket="${CSS.escape(s.cardId)}"]`));
        const start = used;
        used += count;
        if (!socket) return;
        // A planned cable hovers above the socket, a real one sits in it.
        const y = (socket.top + socket.bottom) / 2 - (p.idea ? 16 : 0);
        const all = comb(socket.x, y - RISE, p.idea ? count : perCard.get(s.cardId)!, socket.width - 8);
        const offset = p.idea ? 0 : taken.get(s.cardId) ?? 0;
        if (!p.idea) taken.set(s.cardId, offset + count);
        const ends = all.slice(offset, offset + count);
        if (!ends.length) return;
        const [first, last] = [ends[0]!.x, ends.at(-1)!.x];
        const middle = (first + last) / 2;
        plugs.push({ x: middle, y: y + (middle - socket.x) * SLOPE, width: last - first });
        lines.push(...hanging(from.slice(start, used), intoSocket(ends, socket.x)));
      });
      next.push({ key: p.id, even: lines.filter((_, i) => i % 2 === 0).join(""), odd: lines.filter((_, i) => i % 2).join(""), work: p.work, idea: p.idea ?? false, tone: k % 3, plugs });
    });
    setCables(next);
    // signature stands for everything used above, see its definition
  }, [signature, classic]);

  return (
    <section className="machine" ref={box} data-drop="" data-over={dragging.over !== null} aria-label={t("panel.machine")}>
      {layout === "orbit" && <h1 className="hidden">{t("nav.overview")}</h1>}
      {classic && <svg className="cables" aria-hidden="true">{cables.map((c) => <g key={c.key} data-tone={c.tone} data-work={c.work} data-idea={c.idea}><path d={c.even} /><path className="odd" d={c.odd} />{c.plugs.map((p, i) => <Connector key={i} {...p} />)}</g>)}</svg>}
      <div className="top" data-externals={externals.length > 0}>
      <div className="middle">
      {layout === "orbit" && <h2 className="hidden">{t("nav.models")}</h2>}
      <div className="heads">
        {state.loaded.map((l) => (
          <article key={l.modelId} className="head" data-tone={toneOf(state, l.modelId)} data-work={atWork(l)} data-displaced={plan?.displaces.includes(l.modelId) ?? false}>
            <div>
              <h2>{nameOf(state, l.modelId)}</h2>
              <div className="actions">
                <button className="quiet" onClick={() => void ask(l.modelId)}><Icon name="play" />{t("machine.ask")}</button>
                <button className="quiet" onClick={() => void unload(l.modelId)}><Icon name="eject" />{t("machine.unload")}</button>
              </div>
            </div>
            <p className="speed">{l.tokensPerSecond === null ? <span>{t(l.working ? "machine.reads" : "machine.ready")}</span> : <><b>{n(l.tokensPerSecond, 1)}</b><span>{t("machine.speed")}</span></>}</p>
            <i className="plug" data-plug={l.modelId} style={{ "--layers": layersOf(state, l.modelId) } as React.CSSProperties} />
          </article>
        ))}
        {jobs.map((j) => <LoadingHead key={j.id} job={j} state={state} tone={toneOf(state, j.modelId)} layers={layersOf(state, j.modelId)} />)}
        {!cards.length && !placed.length && <div className="empty"><h2>{t("machine.noCards")}</h2><p>{t("machine.noCardsHint")}</p></div>}
        {state.painters.map((p) => <PainterHead key={p.id} painter={p} state={state} tone={toneOf(state, p.id)} layers={layersOf(state, p.id)} />)}
        <SpareModels places={platesInRow(parseInt(size) || 0, externals.length) - state.painters.length} />
      </div>
      {!placed.some((p) => !p.idea) && cards.length > 0 && <p className="invite">{t(!state.models.some((m) => m.installed) ? "machine.noModels" : layout === "orbit" ? "orbit.hint" : "machine.emptyHint")}</p>}
      </div>
      {externals.length > 0 && <ExternalPlates list={externals} />}
      </div>
      <div className="boards" style={{ "--cards": Math.max(1, row), "--boards": 1 } as React.CSSProperties}>
        <section className="place" style={{ "--row": Math.max(1, row) } as React.CSSProperties}>
          <div className="cards" data-count={cards.length}>
            {cards.map((c, place) => {
              const i = proposal?.shares.findIndex((s) => s.cardId === c.id) ?? -1;
              const share = i >= 0 ? proposal!.shares[i] : undefined;
              return <CardView key={c.id} card={c} number={place + 1} blocks={c.lost ? [] : blocksOn(c.id, state)} rate={state.loaded.filter((l) => l.shares.some((s) => s.cardId === c.id)).reduce((a, l) => a + (l.tokensPerSecond ?? 0), 0)}
                paint={state.painters.find((p) => p.paint?.shares.some((s) => s.cardId === c.id))?.paint ?? undefined} reads={state.loaded.some((l) => l.working && l.tokensPerSecond === null && l.shares.some((s) => s.cardId === c.id))} fills={jobs.some((j) => !j.error && j.shares.some((s) => s.cardId === c.id))} layers={planLayers[i]} preview={proposal?.reason === "already_loaded" ? undefined : share} verdict={proposal && (share || proposal.verdict === "no") ? proposal.verdict : undefined} />;
            })}
          </div>
          <div className="board">
            <span title={cpuName}>{t("machine.cpu")} {cpuPct == null ? n(null) : `${n(cpuPct)} %`}</span>
            <i><i style={{ transform: `scaleX(${((cpuPct ?? 0) / 100).toFixed(2)})` }} /></i>
            <span>{t("machine.ram", { used: n(ramUsedMiB / 1024, 1), total: n(ramTotalMiB / 1024, 1) })}</span>
            <i><i style={{ transform: `scaleX(${(ramTotalMiB ? ramUsedMiB / ramTotalMiB : 0).toFixed(3)})` }} /></i>
          </div>
        </section>
      </div>
    </section>
  );
}
