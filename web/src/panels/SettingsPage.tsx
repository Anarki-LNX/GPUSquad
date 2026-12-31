// Settings of this browser and the choice of the simulated computer.
import { api, attempt, useResource } from "../lib/api";
import { Icon } from "../lib/icons";
import { connect, server, setScenario } from "../lib/server";
import { settings, themes, useLayoutName, useNumber, useText, view } from "../lib/settings";
import { useStore } from "../lib/store";
import { useWide } from "../lib/wide";
import { Section, useTime } from "../pages/parts";
import { Fans } from "../pages/Fans";
import { PictureCard } from "../pages/PictureCard";
import { PowerSection } from "../pages/PowerSection";
import { UsersSection } from "../pages/UsersSection";

function Choice({ label, value, options, onPick }: { label: string; value: string; options: [string, string][]; onPick: (v: string) => void }) {
  return (
    <div className="setting" role="radiogroup" aria-label={label}>
      <b>{label}</b>
      <div className="switch">{options.map(([id, text]) => <button key={id} role="radio" aria-checked={id === value} aria-pressed={id === value} onClick={() => onPick(id)}>{text}</button>)}</div>
    </div>
  );
}

function Backup() {
  const t = useText();
  const n = useNumber();
  const time = useTime();
  const last = useResource<{ at: number; ok: boolean; size: number; second: boolean; error: string } | null>("backup").data;
  if (last === undefined) return null;
  const text = !last ? t("backup.none") : !last.ok ? t("backup.bad", { at: time(last.at), why: last.error }) : `${t("backup.ok", { at: time(last.at), mb: n(last.size / 1e6, 1) })} ${t(last.second ? "backup.second" : "backup.one")}`;
  return <Section title={t("backup.title")} text={text} />;
}

export default function SettingsPage() {
  const t = useText();
  const side = useLayoutName() === "orbit";
  const s = useStore(settings, (v) => v);
  const wide = useWide(); // the menu of a phone is always below
  const state = useStore(server, (v) => v.state)!;
  const info = useStore(server, (v) => v.info)!;
  const set = (key: string) => (v: string) => settings.set({ [key]: v });
  return (
    <section className="page settings">
      <h1>{t("nav.settings")}</h1>
      <Section title={t("nav.modules")} text={t("modules.short")} action={<button onClick={() => view.set({ page: "modules" })}>{t("modules.open")}</button>} />
      <Section title={t("settings.look")} text={t("settings.lookText")}>
      <Choice label={t("settings.theme")} value={s.theme} options={Object.entries(themes).map(([id, th]) => [id, th.name[s.lang]])} onPick={set("theme")} />
      <Choice label={t("settings.language")} value={s.lang} options={[["de", "Deutsch"], ["en", "English"]]} onPick={set("lang")} />
      {wide && (side ? <Choice label={t("settings.nav")} value={s.side} options={[["left", t("settings.nav.left")], ["right", t("settings.nav.right")]]} onPick={set("side")} />
        : <Choice label={t("settings.nav")} value={s.nav} options={[["top", t("settings.nav.top")], ["bottom", t("settings.nav.bottom")]]} onPick={set("nav")} />)}
      <Choice label={t("settings.motion")} value={s.motion} options={(["full", "calm", "none"] as const).map((m) => [m, t(`settings.motion.${m}`)])} onPick={set("motion")} />
      {state.scenarios.length > 0 && <Choice label={t("settings.scenario")} value={state.scenario} options={state.scenarios.map((id) => [id, t(`scenario.${id}`)])} onPick={(v) => void setScenario(v)} />}
      </Section>
      {info.user?.role === "admin" && <Fans />}
      {info.user?.role === "admin" && <PictureCard />}
      {info.user?.role === "admin" && info.power && <PowerSection />}
      {info.user?.role === "admin" && <UsersSection />}
      {info.user?.role === "admin" && info.accounts && <Backup />}
      {info.user && !info.simulated && <Section title={t("settings.account")} text={t("settings.loggedIn", { name: info.user.name })} action={<button onClick={() => void attempt(api("POST", "logout")).then(connect)}><Icon name="leave" />{t("settings.logout")}</button>} />}
      {/* The attribution is part of the licence, see NOTICE.md. */}
      <p className="muted">{info.name} {info.version} · {t("settings.by")} · <a href="https://github.com/Anarki-LNX/GPUSquad" target="_blank" rel="noreferrer">{t("settings.source")}</a></p>
    </section>
  );
}
