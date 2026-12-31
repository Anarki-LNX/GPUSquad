// While a model is dragged, its ribbon cable is pulled out of its plug at the top. Over a
// card the strands split up exactly as the server would spread the layers.
// Drawn on a canvas and only when the pointer moves, so it costs nothing at rest.
import { useLayoutEffect, useRef } from "react";
import { nameOf, planFor, server } from "../lib/server";
import { useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { comb, layersPerShare, type Point } from "../machine/cable";
import { drag, hand } from "./drag";

const colorOf = { good: "--good", tight: "--warn", no: "--bad", unknown: "--bad" } as const;

export function DragCable() {
  const t = useText();
  const { modelId, over } = useStore(drag, (d) => d);
  const state = useStore(server, (s) => s.state);
  const canvas = useRef<HTMLCanvasElement>(null);
  const label = useRef<HTMLDivElement>(null);
  const plan = modelId && state && over !== null ? planFor(state, modelId, over) : undefined;
  const layers = state?.models.find((m) => m.id === modelId)?.layers || 1;

  useLayoutEffect(() => {
    const c = canvas.current;
    if (!c || !modelId) return;
    const scale = Math.min(devicePixelRatio, 2);
    c.width = innerWidth * scale;
    c.height = innerHeight * scale;
    const g = c.getContext("2d")!;
    const css = getComputedStyle(document.documentElement);
    const stroke = css.getPropertyValue(plan ? colorOf[plan.verdict] : "--idle").trim();
    const fits = plan && plan.shares.length > 0;
    const targets: Point[] = [];
    if (fits) {
      layersPerShare(plan.shares, layers).forEach((count, i) => {
        const r = document.querySelector(`[data-socket="${CSS.escape(plan.shares[i]!.cardId)}"]`)?.getBoundingClientRect();
        if (r) targets.push(...comb(r.left + r.width / 2, r.top, count, r.width));
      });
    }
    const draw = () => {
      if (label.current) label.current.style.transform = `translate(${Math.min(hand.x + 16, innerWidth - 250)}px, ${hand.y + 18}px)`;
      const o = hand.origin?.getBoundingClientRect();
      if (!o) return;
      g.setTransform(scale, 0, 0, scale, 0, 0);
      g.clearRect(0, 0, innerWidth, innerHeight);
      g.strokeStyle = stroke;
      g.lineWidth = 1.25;
      for (let i = 0; i < layers; i++) {
        const x = o.left + ((i + 0.5) * o.width) / layers;
        const end = targets[i] ?? { x: hand.x + (i - layers / 2) * 0.9, y: hand.y };
        const bend = targets[i] ? Math.max((end.y - o.bottom) * 0.55, 18) : Math.max(Math.abs(end.y - o.bottom) * 0.5, 30);
        g.globalAlpha = i % 2 ? 0.5 : 0.95;
        g.beginPath();
        g.moveTo(x, o.bottom);
        g.bezierCurveTo(x, o.bottom + bend, end.x, end.y - bend, end.x, end.y);
        g.stroke();
      }
    };
    hand.move = draw;
    draw();
    return () => { hand.move = () => {}; };
  }, [modelId, over, plan?.verdict, plan?.shares.length, layers]);

  if (!modelId || !state) return null;
  return (
    <div className="pull" aria-hidden="true">
      <canvas ref={canvas} />
      <div ref={label} className="tag" data-verdict={plan?.verdict}>
        <strong>{plan ? t(`verdict.${plan.verdict}`) : nameOf(state, modelId)}</strong>
        <span>{!plan ? t("models.pull") : plan.displaces.length ? t("reason.displaces", { names: plan.displaces.map((id) => nameOf(state, id)).join(", ") }) : t(`reason.${plan.reason}`)}</span>
      </div>
    </div>
  );
}
