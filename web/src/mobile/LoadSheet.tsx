// Loads a model without dragging: choose it, see where its layers would go, and
// begin with another card if you like.
import { useState } from "react";
import { Icon } from "../lib/icons";
import type { Fleet } from "../lib/fleet";
import { nameOf, planFor, requestLoad } from "../lib/server";
import { useNumber, useText, view } from "../lib/settings";
import type { Model, Plan } from "../lib/types";
import { layersPerShare } from "../machine/cable";
import { Sheet } from "./Sheet";

const rank = { good: 0, tight: 1, unknown: 2, no: 3 };
/** What fits comes first, what fits only after another one has gone comes later. */
const rankOf = (plan: Plan | undefined) => (plan ? rank[plan.verdict] + (plan.displaces.length ? 0.5 : 0) : 4);

/** The models that can be loaded, the best ones on top. */
export function waiting(state: Fleet): Model[] {
  const busy = new Set([...state.loaded.map((l) => l.modelId), ...state.jobs.filter((j) => j.kind === "load").map((j) => j.modelId)]);
  return state.models.filter((m) => m.installed && !busy.has(m.id)).sort((a, b) => rankOf(planFor(state, a.id, "")) - rankOf(planFor(state, b.id, "")));
}

function Spread({ plan, model, state }: { plan: Plan; model: Model; state: Fleet }) {
  const t = useText();
  const layers = layersPerShare(plan.shares, model.layers);
  if (!plan.shares.length) return null;
  return (
    <ol className="spread" aria-label={t("phone.spread")}>{plan.shares.map((s, i) => (
      <li key={s.cardId} style={{ flexGrow: s.miB }}><b>{t("rates.cardName", { n: state.machine.cards.findIndex((c) => c.id === s.cardId) + 1 })}</b><span>{t(layers[i] === 1 ? "card.layer" : "card.layers", { n: layers[i]! })}</span></li>
    ))}</ol>
  );
}

export function LoadSheet({ state, onClose }: { state: Fleet; onClose: () => void }) {
  const t = useText();
  const n = useNumber();
  const list = waiting(state);
  const [open, setOpen] = useState(list[0]?.id ?? "");
  const [start, setStart] = useState("");
  const loading = state.jobs.some((j) => j.kind === "load" && !j.error);
  const cards = state.machine.cards.map((c, i) => ({ ...c, n: i + 1 })).filter((c) => !c.lost && !c.away);
  return (
    <Sheet title={t("chat.toMachine")} tall onClose={onClose}>
      {loading && <p className="warning">{t("error.busy")}</p>}
      <ul className="choose">{list.map((m) => {
        const plan = planFor(state, m.id, open === m.id ? start : "");
        const swap = plan !== undefined && plan.displaces.length > 0 && plan.verdict !== "no";
        const off = loading || !plan || plan.verdict === "no" || plan.verdict === "unknown";
        return (
          <li key={m.id} data-open={open === m.id}>
            <button className="line" aria-expanded={open === m.id} onClick={() => { setStart(""); setOpen(open === m.id ? "" : m.id); }}>
              <b>{m.name}</b><span>{n(m.weightsMiB / 1024, 1)} GB</span>
              {plan && <span className="verdict" data-verdict={swap ? "tight" : plan.verdict}><b>{t(swap ? "verdict.swap" : `verdict.${plan.verdict}`)}</b> {plan.displaces.length ? t("reason.displaces", { names: plan.displaces.map((id) => nameOf(state, id)).join(", ") }) : t(`reason.${plan.reason}`)}</span>}
            </button>
            {open === m.id && plan && <div className="plan-of">
              <Spread plan={plan} model={m} state={state} />
              {cards.length > 1 && <label className="field"><span>{t("phone.start")}</span><select value={start} onChange={(e) => setStart(e.target.value)}><option value="">{t("phone.auto")}</option>{cards.map((c) => <option key={c.id} value={c.id}>{t("rates.cardName", { n: c.n })}, {c.name}{c.place ? ` · ${c.place}` : ""}</option>)}</select></label>}
              <button className="accent" disabled={off} onClick={() => { onClose(); requestLoad(m.id, start); }}><Icon name="load" />{t("models.load")}</button>
            </div>}
          </li>
        );
      })}</ul>
      {!list.length && <p className="muted">{t("phone.nothing")}</p>}
      <button className="quiet" onClick={() => { onClose(); view.set({ page: "models" }); }}><Icon name="models" />{t("search.title")}</button>
    </Sheet>
  );
}
