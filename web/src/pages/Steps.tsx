// What a model has looked up for an answer: searches, pages and calculations,
// each search with the pages it found.
import { Icon, type IconName } from "../lib/icons";
import { useText } from "../lib/settings";

export interface Step { kind: "search" | "read" | "calculate"; text: string; links?: { title: string; url: string }[]; bad?: boolean }

const icons: Record<Step["kind"], IconName> = { search: "search", read: "file", calculate: "speed" };
const host = (url: string) => { try { return new URL(url).host.replace(/^www\./, ""); } catch { return url; } };
/** Addresses come from the internet, only these two kinds may become links. */
const safe = (url: string) => /^https?:\/\//.test(url);

export function Steps({ list, live }: { list: Step[]; live?: boolean }) {
  const t = useText();
  const what = (s: Step) => (s.kind === "read" ? s.links?.[0]?.title || host(s.text) : s.text);
  return (
    <details className="looked" open={live}>
      <summary>{t(list.length === 1 ? "steps.one" : "steps.many", { n: list.length })}</summary>
      <ol>{list.map((s, i) => (
        <li key={i} data-bad={s.bad}>
          <Icon name={icons[s.kind]} />
          <div><p><b>{t(`steps.${s.kind}`)}</b> {what(s)}{s.bad && <span className="warning"> {t("steps.bad")}</span>}</p>
            {s.links && <p className="links">{s.links.filter((l) => safe(l.url)).map((l, k) => <a key={k} href={l.url} target="_blank" rel="noreferrer noopener" title={l.title}>{host(l.url)}</a>)}</p>}</div>
        </li>
      ))}</ol>
    </details>
  );
}
