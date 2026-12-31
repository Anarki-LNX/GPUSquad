// The least speed of the fans of every card, here and on other computers. Shows
// at once how warm the card is and how fast its fans really turn.
import { api, attempt } from "../lib/api";
import { server } from "../lib/server";
import { useNumber, useText } from "../lib/settings";
import { useStore } from "../lib/store";
import type { Card } from "../lib/types";
import { Section } from "./parts";

const steps = [0, 25, 50, 75, 100];
const set = (cards: Card[], percent: number) => attempt(Promise.all(cards.map((c) => api("PUT", "fans", { card: c.id, percent }))));

export function Fans() {
  const t = useText();
  const n = useNumber();
  const cards = useStore(server, (s) => s.state?.machine.cards) ?? [];
  const usable = cards.filter((c) => c.fanSet && !c.away && !c.lost);
  if (!cards.length) return null;
  const row = (key: string, title: string, note: string, of: Card[], now: number | undefined) => (
    <div key={key} className="setting" role="radiogroup" aria-label={title}>
      <b>{title}<small className="muted">{note}</small></b>
      {of.length > 0 && <div className="switch">{steps.map((p) => <button key={p} role="radio" aria-checked={p === now} aria-pressed={p === now} onClick={() => void set(of, p)}>{p ? `${n(p)} %` : t("fans.auto")}</button>)}</div>}
    </div>
  );
  const same = usable.every((c) => c.fanMin === usable[0]!.fanMin) ? usable[0]?.fanMin : undefined;
  return (
    <Section title={t("fans.title")} text={t("fans.text")}>
      {usable.length > 1 && row("all", t("fans.all"), "", usable, same)}
      {cards.map((c, i) => row(c.id, `${i + 1}  ${c.name}${c.place ? ` · ${c.place}` : ""}`,
        [c.tempC === null ? "" : `${n(c.tempC)} °C`, c.fanRpm === null ? "" : `${n(c.fanRpm)} ${t("card.rpm")}`, c.lost ? t("card.lost") : c.away ? t("machine.away") : c.fanFailed ? t("fans.failed") : c.fanSet ? "" : t("fans.fixed")].filter(Boolean).join(", "),
        usable.includes(c) ? [c] : [], c.fanMin))}
    </Section>
  );
}
