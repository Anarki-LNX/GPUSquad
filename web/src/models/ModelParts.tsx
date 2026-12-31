// Parts that show a model outside the machine: whether it fits, the button to
// load it, and the small plates of the models that wait beside the active ones.
import { Icon } from "../lib/icons";
import { nameOf, planFor, requestLoad, server } from "../lib/server";
import { useNumber, useText, view } from "../lib/settings";
import { createStore, useStore } from "../lib/store";
import type { Model, ServerState } from "../lib/types";
import { startDrag } from "./drag";

/** Says whether a model fits, in a colour and in words. */
export function VerdictLine({ model, state }: { model: Model; state: ServerState }) {
  const t = useText();
  const plan = planFor(state, model.id, "");
  if (!plan) return null;
  if (plan.reason === "already_loaded") return <p className="verdict" data-verdict="loaded"><b>{t("models.loaded")}</b></p>;
  return (
    <p className="verdict" data-verdict={plan.displaces.length && plan.verdict !== "no" ? "tight" : plan.verdict}>
      <b>{t(plan.displaces.length && plan.verdict !== "no" ? "verdict.swap" : `verdict.${plan.verdict}`)}</b>{" "}
      {plan.displaces.length ? t("reason.displaces", { names: plan.displaces.map((id) => nameOf(state, id)).join(", ") }) : t(`reason.${plan.reason}`)}
    </p>
  );
}

/** Button that loads a model with automatic placement. */
export function LoadButton({ model, state }: { model: Model; state: ServerState }) {
  const t = useText();
  const plan = planFor(state, model.id, "");
  const off = !plan || plan.reason === "already_loaded" || plan.verdict === "no" || plan.verdict === "unknown" || state.jobs.some((j) => j.kind === "load");
  return <button className="primary" disabled={off} onClick={() => requestLoad(model.id, "")}><Icon name="load" />{t("models.load")}</button>;
}

/** The waiting model under the pointer; its cable is shown as an idea. */
export const peek = createStore<{ modelId: string | null }>({ modelId: null });

/** One row of plates; more would hide the cables. The rest is on the page for models. */
const IN_A_ROW = 6;
const PLATE = 340; // px, a usual one with its gap
const EXTERNAL = 240; // px, one column of external models

/** How many plates fit side by side in the overview. */
export const platesInRow = (width: number, externals: number) =>
  Math.min(IN_A_ROW, Math.floor((width - (externals > 2 ? 2 : Math.min(externals, 1)) * EXTERNAL) / PLATE));

/** Installed models that are not loaded, small beside the active ones. The plug
 * at the lower edge is the end of the cable: pull it onto a card. */
/** The models that wait. places is the room beside the plates for pictures. */
export function SpareModels({ places }: { places: number }) {
  const t = useText();
  const n = useNumber();
  const state = useStore(server, (s) => s.state)!;
  const busy = new Set([...state.loaded.map((l) => l.modelId), ...state.jobs.filter((j) => j.kind === "load").map((j) => j.modelId)]);
  const spare = state.models.filter((m) => m.installed && !busy.has(m.id));
  // What fits comes first, what cannot run at all only appears on the page for models.
  const rank = { good: 0, tight: 1, unknown: 2, no: 3 };
  const rankOf = (id: string) => { const p = planFor(state, id, ""); return p ? rank[p.verdict] + (p.displaces.length ? 0.5 : 0) : 3; };
  const useful = spare.filter((m) => rankOf(m.id) < 3).sort((a, b) => rankOf(a.id) - rankOf(b.id)).slice(0, Math.max(1, places - busy.size));
  const rest = spare.length - useful.length;
  return (
    <>
      {useful.map((m) => {
        const plan = planFor(state, m.id, "");
        const swap = plan && plan.displaces.length > 0 && plan.verdict !== "no";
        const reason = !plan ? "" : swap ? t("reason.displaces", { names: plan.displaces.map((id) => nameOf(state, id)).join(", ") }) : t(`reason.${plan.reason}`);
        return (
          <article key={m.id} className="spare" title={reason} onPointerDown={(e) => startDrag(m.id, e)}
            onPointerEnter={() => peek.set({ modelId: m.id })} onPointerLeave={() => peek.set({ modelId: null })} onFocus={() => peek.set({ modelId: m.id })} onBlur={() => peek.set({ modelId: null })}>
            <h3>{m.name}</h3>
            <p><span className="gb"><b>{n(m.weightsMiB / 1024, 1)}</b> GB</span> <b data-verdict={swap ? "tight" : plan?.verdict}>{plan && t(swap ? "verdict.swap" : `verdict.${plan.verdict}`)}</b></p>
            <LoadButton model={m} state={state} />
            <button data-grip className="plug" data-plug={m.id} tabIndex={-1} aria-hidden="true" style={{ "--layers": m.layers } as React.CSSProperties} />
          </article>
        );
      })}
      {rest > 0 && <button className="quiet rest" onClick={() => view.set({ page: "models" })}>{t("models.rest", { n: rest })}</button>}
    </>
  );
}
