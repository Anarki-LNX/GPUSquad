// The bar at the lower edge of a phone, within reach of the thumb. What does not
// fit is behind the last button.
import { useEffect, useState } from "react";
import { Icon } from "../lib/icons";
import { atWork } from "../lib/fleet";
import { server, usePages } from "../lib/server";
import { itemOf, settings, themes, useNumber, useText, view, type MenuPage } from "../lib/settings";
import { useStore } from "../lib/store";
import { firstOf } from "./bar";
import { troubleOf } from "./cards";
import { followKeyboard } from "./keyboard";
import { Sheet } from "./Sheet";

/** The bar of the phone itself takes the colour of the page. */
function followTheme(): () => void {
  const meta = document.head.appendChild(document.createElement("meta"));
  meta.name = "theme-color";
  const paint = () => { meta.content = themes[settings.get().theme]?.vars.bg ?? ""; };
  paint();
  const stop = settings.subscribe(paint);
  return () => { stop(); meta.remove(); };
}

export default function PhoneFrame() {
  const t = useText();
  const n = useNumber();
  const page = useStore(view, (v) => itemOf(v.page));
  const pages = usePages();
  const first = firstOf(pages);
  const others = pages.filter((p) => !first.includes(p));
  const info = useStore(server, (s) => s.info);
  const speed = useStore(server, (s) => s.state?.loaded.reduce((a, l) => a + (l.tokensPerSecond ?? 0), 0) ?? 0);
  const work = useStore(server, (s) => s.state?.loaded.some((l) => atWork(l)) || s.state?.painters.some((p) => p.paint) || false);
  const trouble = useStore(server, (s) => s.state?.machine.cards.some((c) => troubleOf(c)?.tone === "bad") ?? false);
  const [more, setMore] = useState(false);
  useEffect(followKeyboard, []);
  useEffect(followTheme, []);
  const go = (p: MenuPage) => { setMore(false); view.set({ page: p }); };
  const state = t(trouble ? "phone.trouble" : work ? "machine.works" : "machine.rests");
  return (
    <>
      <nav className="tabs" aria-label={t("nav.label")}>
        {first.map((p) => (
          <button key={p} aria-current={p === page ? "page" : undefined} onClick={() => go(p)}>
            <Icon name={p} />{p === "overview" && <><i className="lamp" data-bad={trouble} data-on={work} /><span className="hidden">{state}</span></>}
            <span>{p === "overview" && speed > 0 && page !== p ? `${n(speed, 1)} ${t("phone.tps")}` : t(`nav.${p}`)}</span>
          </button>
        ))}
        <button aria-haspopup="dialog" aria-current={others.includes(page) ? "page" : undefined} onClick={() => setMore(true)}><Icon name="more" /><span>{t("nav.more")}</span></button>
      </nav>
      {more && <Sheet title={t("nav.more")} onClose={() => setMore(false)}>
        <div className="tiles">
          {others.map((p) => <button key={p} aria-current={p === page ? "page" : undefined} onClick={() => go(p)}><Icon name={p} />{t(`nav.${p}`)}</button>)}
          <button onClick={() => { setMore(false); view.set({ palette: true }); }}><Icon name="search" />{t("nav.search")}</button>
        </div>
        {info?.simulated ? <p className="warning">{t("simulation.mark")}</p> : !window.isSecureContext && <p className="warning">{t("insecure.hint")}</p>}
      </Sheet>}
    </>
  );
}
