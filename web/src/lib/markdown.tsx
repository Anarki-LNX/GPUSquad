// Shows answers of models: paragraphs, lists, headings, bold and code. Everything
// becomes React text, so nothing in an answer can ever run as HTML.
import { Fragment, type ReactNode } from "react";
import { Icon } from "./icons";
import { useText } from "./settings";

/** Links are shown, not followed: an answer of a model must not lead anywhere by a click. */
/** Links to files and the like lead nowhere here, only their text stays. */
const links = (text: string) => text.replace(/\[([^\]\n]+)\]\((?!https?:\/\/)[^)\s]+\)/g, "$1");
const isLink = /^\[([^\]\n]+)\]\((https?:\/\/[^)\s]+)\)$/;
const isAddress = /^https?:\/\/\S+$/;
const hostOf = (url: string) => { try { return new URL(url).host.replace(/^www\./, ""); } catch { return ""; } };

/** A link of a model always shows where it really leads. */
function Out({ url, text }: { url: string; text: string }) {
  const host = hostOf(url);
  if (!host) return text;
  return <><a href={url} target="_blank" rel="noreferrer noopener" title={url}>{text}</a>{!text.toLowerCase().includes(host.toLowerCase()) && <small className="muted"> ({host})</small>}</>;
}

const inline = (text: string): ReactNode => links(text).split(/(`[^`\n]+`|\*\*[^*\n]+\*\*|\[[^\]\n]+\]\(https?:\/\/[^)\s]+\)|https?:\/\/[^\s<>"')\]]*[^\s<>"')\].,;:!?])/).map((part, i) => {
  const link = isLink.exec(part);
  return link ? <Out key={i} url={link[2]!} text={link[1]!.replaceAll("**", "")} />
    : isAddress.test(part) ? <Out key={i} url={part} text={part.length > 60 ? `${part.slice(0, 57)}…` : part} />
      : part.length > 2 && part.startsWith("`") ? <code key={i}>{part.slice(1, -1)}</code>
        : part.length > 4 && part.startsWith("**") ? <strong key={i}>{inline(part.slice(2, -2))}</strong> : <Fragment key={i}>{part}</Fragment>;
});

function Code({ text, lang }: { text: string; lang: string }) {
  const t = useText();
  return (
    <figure className="code">
      <figcaption>{lang}{navigator.clipboard && <button className="quiet" onClick={() => void navigator.clipboard.writeText(text)}><Icon name="file" />{t("copy")}</button>}</figcaption>
      <pre>{text}</pre>
    </figure>
  );
}

type Kind = "code" | "list" | "numbers" | "head" | "table" | "text";

/** What a single line looks like. Models often leave out the empty line between
 * a heading, a list and the text around it, so every line decides for itself. */
const kindOf = (line: string): Kind => (/^\s*[-*+] /.test(line) ? "list" : /^\s*\d+[.)] /.test(line) ? "numbers" : /^#{1,6} /.test(line) ? "head" : "text");
const ruler = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)+\|?\s*$/;

/** Splits a text into blocks. An unfinished code block at the end counts as code. */
export function blocksOf(text: string): { kind: Kind; body: string; lang: string }[] {
  const out: ReturnType<typeof blocksOf> = [];
  text.split(/^```/m).forEach((part, i) => {
    if (i % 2) {
      const [lang = "", ...rest] = part.split("\n");
      out.push({ kind: "code", lang: lang.trim(), body: rest.join("\n").replace(/\n$/, "") });
      return;
    }
    let open: { kind: Kind; body: string; lang: string } | undefined;
    const lines = part.split("\n");
    lines.forEach((line, k) => {
      if (!line.trim() || /^\s*([-*_])(\s*\1){2,}\s*$/.test(line)) return void (open = undefined);
      if (open?.kind === "table" && line.includes("|")) return void (open.body += `\n${line}`);
      const kind = line.includes("|") && ruler.test(lines[k + 1] ?? "") ? "table" : kindOf(line);
      // An indented line continues the item of a list.
      const goesOn = open && kind !== "head" && open.kind !== "head" && (open.kind === kind || (kind === "text" && open.kind !== "table" && /^\s{2,}/.test(line)));
      if (open && goesOn) open.body += (open.kind === kind ? "\n" : " ") + (kind === "text" ? line.trim() : line);
      else out.push((open = { kind, body: line.trim(), lang: "" }));
    });
  });
  return out;
}

const cells = (row: string) => row.trim().replace(/^\||\|$/g, "").split(/(?<!\\)\|/).map((c) => c.trim().replaceAll("\\|", "|"));

/** Columns with a colon on the right of the ruler, or only numbers, are aligned to the right. */
function Table({ body }: { body: string }) {
  const [head = "", marks = "", ...rest] = body.split("\n");
  const rows = rest.map(cells);
  const right = cells(marks).map((m, c) => m.endsWith(":") || (rows.length > 0 && rows.every((r) => /^[*\s]*[-+]?[\d.,]+[\s%€*]*$/.test(r[c] ?? ""))));
  const row = (list: string[], Tag: "th" | "td") => cells(head).map((_, c) => <Tag key={c} data-right={right[c] || undefined}>{inline(list[c] ?? "")}</Tag>);
  return <div className="grid-table"><table><thead><tr>{row(cells(head), "th")}</tr></thead><tbody>{rows.map((r, k) => <tr key={k}>{row(r, "td")}</tr>)}</tbody></table></div>;
}

export function Markdown({ text }: { text: string }) {
  return <>{blocksOf(text).map((b, i) => {
    if (b.kind === "code") return <Code key={i} text={b.body} lang={b.lang} />;
    if (b.kind === "table") return <Table key={i} body={b.body} />;
    if (b.kind === "head") return <h3 key={i}>{inline(b.body.replace(/^#+ /, ""))}</h3>;
    const items = b.body.split("\n").map((l, k) => <li key={k}>{inline(l.replace(/^\s*(?:[-*+]|\d+[.)]) /, ""))}</li>);
    if (b.kind === "list") return <ul key={i}>{items}</ul>;
    if (b.kind === "numbers") return <ol key={i} start={parseInt(b.body, 10)}>{items}</ol>;
    return <p key={i}>{inline(b.body)}</p>;
  })}</>;
}
