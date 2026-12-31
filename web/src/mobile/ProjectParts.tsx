// A project on a phone: one part at a time instead of two halves side by side.
import { Icon } from "../lib/icons";
import { useText } from "../lib/settings";

export const parts = ["talk", "file", "files", "preview", "options"] as const;
export type Part = (typeof parts)[number];

/** The tab of the file that belongs to a part. "file" keeps the last one, if it is a text. */
export const tabOf = <T extends string>(part: Part, tab: T): T | "stand" | "files" | "preview" =>
  part === "files" || part === "preview" ? part : tab === "files" || tab === "preview" ? "stand" : tab;

export function ProjectParts({ part, page, onPick }: { part: Part; page: boolean; onPick: (part: Part) => void }) {
  const t = useText();
  return (
    <div className="switch parts-of" role="tablist" aria-label={t("nav.projects")}>
      {parts.filter((p) => p !== "preview" || page).map((p) => <button key={p} role="tab" aria-selected={p === part} aria-pressed={p === part} aria-label={p === "options" ? t("phone.options") : undefined} onClick={() => onPick(p)}>{p === "options" ? <Icon name="settings" /> : t(p === "talk" ? "phone.talk" : p === "file" ? "phone.file" : `projects.tab.${p}`)}</button>)}
    </div>
  );
}
