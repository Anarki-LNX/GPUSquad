// The model that paints pictures. It has a fixed plate like the language models,
// but it only lies on a card while it paints: then a cable leads there.
import { useNumber, useText } from "../lib/settings";
import { type Fleet, type PainterOf } from "../lib/fleet";
import { Icon } from "../lib/icons";
import { view } from "../lib/settings";

/** What the painter does right now, or which card it would take. */
export function usePainterText(state: Fleet) {
  const t = useText();
  const number = (id: string) => state.machine.cards.findIndex((c) => c.id === id) + 1;
  return (p: PainterOf) => {
    if (p.paint) return p.paint.step ? t("painter.step", { n: p.paint.step, of: p.paint.steps }) : t("painter.reads");
    if (p.reserved) return t(p.cards.length ? "painter.has" : "painter.taken", { card: number(p.reserved) });
    return p.cards.length ? t(p.cards.length > 1 ? "painter.wouldTakeMore" : "painter.wouldTake", { cards: p.cards.map(number).sort((a, b) => a - b).join(` ${t("and")} `) }) : t("painter.noRoom");
  };
}

export function PainterHead({ painter: p, state, tone, layers }: { painter: PainterOf; state: Fleet; tone: number; layers: number }) {
  const t = useText();
  const n = useNumber();
  const text = usePainterText(state)(p);
  const part = p.paint?.steps ? p.paint.step / p.paint.steps : 0;
  return (
    <article className={p.paint ? "head" : "spare painter"} data-tone={tone} data-loading={!!p.paint} style={{ "--part": part } as React.CSSProperties}>
      {p.paint ? <>
        <i className="fill" />
        <div><h2>{p.name}</h2><p className="muted">{t("card.painting")}</p></div>
        <p className="speed"><b>{n(Math.floor(part * 100))}<em>%</em></b><span>{text}</span></p>
        <i className="plug" data-plug={p.id} style={{ "--layers": layers } as React.CSSProperties} />
      </> : <>
        <h3 title={t("painter.what")}>{p.name}</h3>
        <p><b data-verdict={p.cards.length ? "good" : "tight"}>{text}</b></p>
        <button className="quiet" onClick={() => view.set({ page: "pictures" })}><Icon name="pictures" />{t("nav.pictures")}</button>
      </>}
    </article>
  );
}
