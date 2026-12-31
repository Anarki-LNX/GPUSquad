// The command search (Ctrl+K): everything the UI can do, without the mouse.
import { Command } from "cmdk";
import { ask, planFor, requestLoad, server, setScenario, unload, usePages } from "../lib/server";
import { settings, themes, useText, view } from "../lib/settings";
import { useStore } from "../lib/store";
import { applyPreset, presets } from "../workspace/layout";
import { wanted } from "../terminal/TerminalPage";

export default function CommandPalette() {
  const t = useText();
  const lang = useStore(settings, (s) => s.lang);
  const state = useStore(server, (s) => s.state);
  const pages = usePages();
  const close = () => view.set({ palette: false });
  const item = (text: string, action: () => void) => <Command.Item key={text} value={text} onSelect={() => { close(); action(); }}>{text}</Command.Item>;
  return (
    <Command.Dialog open onOpenChange={(o) => !o && close()} label={t("nav.search")} loop>
      <Command.Input placeholder={t("palette.placeholder")} />
      <Command.List>
        <Command.Empty>{t("palette.empty")}</Command.Empty>
        {state && <Command.Group heading={t("palette.models")}>
          {state.models.filter((m) => m.installed).map((m) => state.loaded.some((l) => l.modelId === m.id)
            ? [item(t("palette.ask", { name: m.name }), () => void ask(m.id)), item(t("palette.unload", { name: m.name }), () => void unload(m.id))]
            : planFor(state, m.id, "")?.verdict !== "no" && item(t("palette.load", { name: m.name }), () => requestLoad(m.id, "")))}
        </Command.Group>}
        <Command.Group heading={t("palette.go")}>{[...pages, "modules" as const].map((p) => item(t(`nav.${p}`), () => view.set({ page: p })))}</Command.Group>
        {matchMedia("(min-width: 900px)").matches && <Command.Group heading={t("palette.layout")}>{presets.map((p) => item(t(`layout.${p}`), () => applyPreset(p)))}{item(t("terminal.new"), () => { view.set({ page: "terminal" }); wanted.set({ n: wanted.get().n + 1 }); })}</Command.Group>}
        <Command.Group heading={t("palette.look")}>{Object.entries(themes).map(([id, th]) => item(`${t("settings.theme")}: ${th.name[lang]}`, () => settings.set({ theme: id })))}</Command.Group>
        {state && state.scenarios.length > 0 && <Command.Group heading={t("palette.sim")}>{state.scenarios.map((id) => item(t(`scenario.${id}`), () => void setScenario(id)))}</Command.Group>}
      </Command.List>
    </Command.Dialog>
  );
}
