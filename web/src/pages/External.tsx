// Everything that runs elsewhere: first the ways to connect something, then what
// is connected.
import { useState } from "react";
import { useResource } from "../lib/api";
import { Icon, type IconName } from "../lib/icons";
import { server } from "../lib/server";
import { Logo } from "../lib/logos";
import { useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { MachineForm, MachineItems } from "./Machines";
import { ProviderForm, ProviderItems, type Source } from "./Providers";
import { PlanForm, PlanItems, type Plan } from "./ChatGPT";
import { Section, Status } from "./parts";

const ways: { id: string; icon: IconName }[] = [{ id: "machine", icon: "overview" }, { id: "openai", icon: "sources" }, { id: "anthropic", icon: "sources" }, { id: "other", icon: "sources" }];

export function External() {
  const t = useText();
  const info = useStore(server, (s) => s.info);
  const machines = useStore(server, (s) => s.state?.net?.length ?? 0);
  const admin = info?.user?.role === "admin";
  const sources = useResource<Source[]>("sources");
  const plans = useResource<Plan[]>("chatgpt");
  const [way, setWay] = useState("");
  const [byPlan, setByPlan] = useState(true); // OpenAI has two ways to pay
  const close = () => setWay("");
  // Everybody may use the own plan, all else is for admins. A simulated computer
  // has no use for more cards.
  const offered = ways.filter((w) => (w.id === "openai" ? admin || !plans.missing : admin && (w.id !== "machine" || !info?.simulated)));
  const planned = !admin || (byPlan && !plans.missing);
  const count = machines + (sources.data?.length ?? 0) + (plans.data?.length ?? 0);
  return (
    <>
      <Section title={t("external.connect")} text={t(admin ? "external.question" : "external.onlyAdmin")}>
          <div className="ways">{offered.map((w) => (
            <button key={w.id} aria-expanded={way === w.id} onClick={() => setWay(way === w.id ? "" : w.id)}>
              {w.id === "openai" || w.id === "anthropic" ? <Logo kind={w.id} host="" /> : <Icon name={w.icon} />}<b>{t(`external.${w.id}`)}</b><span>{t(`external.${w.id}Text`)}</span>
            </button>
          ))}</div>
          {way === "machine" && <MachineForm onClose={close} />}
          {way === "openai" && admin && !plans.missing && <div className="switch" role="group" aria-label={t("external.pay")}>{[true, false].map((plan) => <button key={String(plan)} aria-pressed={plan === byPlan} onClick={() => setByPlan(plan)}>{t(plan ? "external.byPlan" : "external.byKey")}</button>)}</div>}
          {way === "openai" && planned && <PlanForm onClose={close} onDone={() => { close(); plans.reload(); }} />}
          {way && way !== "machine" && !(way === "openai" && planned) && <ProviderForm key={way} kind={way} onClose={close} onDone={() => { close(); sources.reload(); }} />}
      </Section>
      <Section title={t("external.connected")} text={count ? undefined : sources.data && t("sources.none")}>
        <Status of={sources} />
        <ul className="library remote"><MachineItems admin={admin} /><PlanItems plans={plans} /><ProviderItems sources={sources} admin={admin} /></ul>
      </Section>
    </>
  );
}
