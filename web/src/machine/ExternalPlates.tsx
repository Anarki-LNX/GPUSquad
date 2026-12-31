// External models on the right of the local ones: small plates with mark, use and state.
import { Logo } from "../lib/logos";
import type { External } from "../lib/externals";
import { settings, useNumber, useText, view } from "../lib/settings";
import { useStore } from "../lib/store";
import { chatWith } from "../pages/Providers";

function Plate({ of: x }: { of: External }) {
  const t = useText();
  const n = useNumber();
  const lang = useStore(settings, (s) => s.lang);
  const short = (v: number) => new Intl.NumberFormat(lang, { notation: "compact", maximumSignificantDigits: 3 }).format(v);
  const state = x.running ? "work" : x.error ? "error" : "ready";
  return (
    <button className="external" data-state={state} title={`${x.host}. ${t("external.month", { n: x.month.requests, input: short(x.month.input), output: short(x.month.output) })}`}
      onClick={() => { chatWith.set({ modelId: x.id }); view.set({ page: "chat" }); }}>
      <Logo kind={x.kind} host={x.host} />
      <b>{x.name}</b>
      <em>{x.running ? (x.tokensPerSecond ? `${n(x.tokensPerSecond)} ${t("external.speed")}` : t("external.works")) : t(x.error ? "external.failed" : "external.ready")}</em>
      <span className="what">{x.model}</span>
      {x.error && !x.running ? <span className="warning">{t(`error.${x.error}`)}</span> : <>
        <span>{t("external.today")} <b>{short(x.today.input)}</b> {t("external.in")}, <b>{short(x.today.output)}</b> {t("external.out")}</span>
        <span>{t("external.requests", { n: x.today.requests })}{x.waitMs > 0 && `, ${t("external.wait", { s: n(x.waitMs / 1000, 1) })}`}</span>
        {!!x.lastPerSecond && !x.running && <span>{t("external.last", { v: n(x.lastPerSecond, 1) })}</span>}
        {x.limit > 0 && <span className="limit" title={t("external.left", { left: short(x.left), limit: short(x.limit) })}><i style={{ width: `${Math.min(100, (x.left / x.limit) * 100)}%` }} /></span>}
      </>}
    </button>
  );
}

/** All plates stand on the right, in two columns when there are more than two. */
export const ExternalPlates = ({ list }: { list: External[] }) => (
  <div className="externals" data-wide={list.length > 2}>{list.map((x) => <Plate key={x.id} of={x} />)}</div>
);
