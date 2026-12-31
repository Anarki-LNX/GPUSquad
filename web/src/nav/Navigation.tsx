// The menu that is always visible: at the top or bottom. Phones have their own, see mobile.
// The lamp and the readings beside it show at any time whether the machine works.
import { Brand } from "../lib/brand";
import { Icon } from "../lib/icons";
import { atWork } from "../lib/fleet";
import { server, usePages } from "../lib/server";
import { itemOf, useNumber, useText, view } from "../lib/settings";
import { useStore } from "../lib/store";

/** From this temperature on a card stands out, a few degrees below where it slows down. */
export const HOT = 80;

function Pulse() {
  const t = useText();
  const n = useNumber();
  const last = useStore(server, (s) => s.samples.at(-1));
  // Everybody sees on every page what the cards do.
  const speed = useStore(server, (s) => s.state?.loaded.reduce((a, l) => a + (l.tokensPerSecond ?? 0), 0) ?? 0);
  const reads = useStore(server, (s) => s.state?.loaded.some((l) => atWork(l)) ?? false);
  const paint = useStore(server, (s) => s.state?.painters.find((p) => p.paint)?.paint ?? null);
  const measures = useStore(server, (s) => s.state?.jobs.some((j) => j.kind === "benchmark" && !j.error) ?? false);
  const cards = useStore(server, (s) => s.state?.machine.cards);
  const temps = cards?.map((c) => c.tempC) ?? [];
  const work = reads || paint !== null || measures;
  return (
    <span className="pulse" data-work={work}>
      <i className="lamp" /><span className="hidden">{t(work ? "machine.works" : "machine.rests")}</span>
      {speed > 0 ? <span className="act">{n(speed, 1)} {t("card.tps")}</span> : reads && <span className="act">{t("machine.reads")}</span>}
      {measures && <span className="act">{t("job.benchmark")}</span>}
      {paint && <span className="act">{paint.step ? t("nav.paints", { n: paint.step, of: paint.steps }) : t("painter.reads")}</span>}
      {last && last[1] !== null && <span title={t("history.power")}>{n(last[1])} W</span>}
      {temps.some((v) => v !== null) && <span className="temps">{temps.map((v, i) => <span key={i} title={`${t("rates.cardName", { n: i + 1 })}, ${t("card.temp")}`} data-hot={(v ?? 0) >= HOT}><small>{i + 1}</small>{v === null ? "–" : `${n(v)}°`}</span>)}</span>}
    </span>
  );
}

/** Main menu with the logo, the state of the machine and the command search. */
export function Navigation() {
  const t = useText();
  const current = useStore(view, (v) => itemOf(v.page));
  const pages = usePages();
  const info = useStore(server, (s) => s.info);
  const search = () => view.set({ palette: true });
  return (
    <header className="nav">
      {info && <Brand name={info.name} />}
      <nav aria-label={t("nav.label")}>
        {pages.map((p) => (
          <button key={p} aria-current={p === current ? "page" : undefined} onClick={() => view.set({ page: p })}><Icon name={p} /><span>{t(`nav.${p}`)}</span></button>
        ))}
      </nav>
      {info?.simulated && <span className="simulated" title={t("simulation.hint")}>{t("simulation")}</span>}
      {info && !info.simulated && !window.isSecureContext && <span className="simulated" title={t("insecure.hint")}>{t("insecure")}</span>}
      <Pulse />
      <button className="quiet search" onClick={search}><Icon name="search" />{t("nav.search")}<kbd>Ctrl K</kbd></button>
    </header>
  );
}
