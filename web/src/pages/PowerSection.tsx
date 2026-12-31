// Restarts or switches off the computer. Says before what gets lost by it.
import { useState } from "react";
import { api, attempt } from "../lib/api";
import { Icon } from "../lib/icons";
import { nameOf, server } from "../lib/server";
import { useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { Confirm, Section } from "./parts";

type What = "reboot" | "poweroff";

export function PowerSection() {
  const t = useText();
  const state = useStore(server, (s) => s.state)!;
  const online = useStore(server, (s) => s.online);
  const [ask, setAsk] = useState<What>();
  const [sent, setSent] = useState<What>();
  const running = [...state.loaded.map((l) => nameOf(state, l.modelId)), ...state.jobs.filter((j) => !j.error).map((j) => j.title), ...(state.painting?.length ? [t("nav.pictures")] : [])];
  const go = async (what: What) => { if (await attempt(api("POST", `power/${what}`).then(() => true))) setSent(what); };
  return (
    <Section title={state.machine.name || t("power.title")} text={t(sent ? `power.sent.${sent}` : "power.text")} action={
      <div className="actions">
        <button disabled={!online} onClick={() => setAsk("reboot")}><Icon name="restart" />{t("power.reboot")}</button>
        <button disabled={!online} onClick={() => setAsk("poweroff")}><Icon name="power" />{t("power.poweroff")}</button>
      </div>}>
      {ask && <Confirm title={t(`power.ask.${ask}`, { name: state.machine.name })} yes={t(`power.${ask}`)} onYes={() => void go(ask)} onClose={() => setAsk(undefined)}
        text={[running.length ? t("power.running", { names: running.join(", ") }) : t("power.idle"), t(`power.after.${ask}`)].join(" ")} />}
    </Section>
  );
}
