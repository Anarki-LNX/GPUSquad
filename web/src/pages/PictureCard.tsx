// Which card paints pictures: any that is free, or always the same one. Says what
// that means for the language models before somebody chooses.
import { api, attempt } from "../lib/api";
import { nameOf, server } from "../lib/server";
import { useNumber, useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { Section } from "./parts";

export function PictureCard() {
  const t = useText();
  const n = useNumber();
  const state = useStore(server, (s) => s.state)!;
  const painter = state.painter;
  if (!painter) return null;
  const cards = state.machine.cards.filter((c) => !c.net); // pictures are painted here
  const kept = cards.find((c) => c.id === painter.reserved);
  const number = (id: string) => cards.findIndex((c) => c.id === id) + 1;
  const fits = (total: number | null) => total !== null && total >= painter.needMiB;
  const all = cards.reduce((a, c) => a + (c.lost ? 0 : c.vramTotalMiB ?? 0), 0);
  const left = all - (kept?.vramTotalMiB ?? 0);
  const there = kept ? state.loaded.filter((l) => l.shares.some((s) => s.cardId === kept.id)).map((l) => nameOf(state, l.modelId)) : [];
  const set = (card: string) => void attempt(api("PUT", "pictures/card", { card }));
  return (
    <Section title={t("picturecard.title")} text={t("picturecard.text", { name: painter.name })}>
      <div className="setting" role="radiogroup" aria-label={t("picturecard.title")}>
        <b>{t("picturecard.which")}</b>
        <div className="switch">
          <button role="radio" aria-checked={!painter.reserved} aria-pressed={!painter.reserved} onClick={() => set("")}>{t("picturecard.auto")}</button>
          {cards.map((c) => <button key={c.id} role="radio" aria-checked={c.id === painter.reserved} aria-pressed={c.id === painter.reserved} disabled={c.lost || !fits(c.vramTotalMiB)} title={fits(c.vramTotalMiB) ? undefined : t("picturecard.small", { gb: n(painter.needMiB / 1024, 1) })} onClick={() => set(c.id)}>{t("rates.cardName", { n: number(c.id) })}</button>)}
        </div>
      </div>
      <ul className="hints">
        {kept ? <>
          <li>{t("picturecard.fixed", { n: number(kept.id) })}</li>
          <li>{t("picturecard.cost", { left: n(left / 1024), all: n(all / 1024) })}</li>
          {there.length > 0 && <li className="warning">{t("picturecard.there", { n: number(kept.id), names: there.join(", ") })}</li>}
        </> : <>
          <li>{t("picturecard.any")}</li>
          <li>{t("picturecard.full")}</li>
        </>}
        <li>{t("picturecard.back")}</li>
      </ul>
    </Section>
  );
}
