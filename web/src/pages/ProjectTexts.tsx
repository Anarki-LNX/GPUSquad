// A text of the workspace or of a project: readable, and changeable by hand. If
// somebody else was faster, nothing is overwritten.
import { useEffect, useState } from "react";
import { api, attempt } from "../lib/api";
import { Icon } from "../lib/icons";
import { Markdown } from "../lib/markdown";
import { useText } from "../lib/settings";

export interface TextFile { path: string; text: string }

/** Lines like **Kurz:** at the top describe a file; the title is already in the head. */
const body = (text: string) => text.replace(/^# [^\n]*\n+/, "");

export function TextView({ file, save, locked, plain, onDirty }: { file: TextFile; save: string; locked?: boolean; plain?: boolean; onDirty: () => void }) {
  const t = useText();
  const [draft, setDraft] = useState<string>();
  useEffect(() => setDraft(undefined), [file.path]);
  const store = async () => {
    if (await attempt(api("PUT", save, { path: file.path, text: draft, before: file.text })) === undefined) return;
    setDraft(undefined);
    onDirty();
  };
  if (draft !== undefined) return (
    <div className="edit">
      <textarea value={draft} aria-label={file.path} spellCheck={!plain} onChange={(e) => setDraft(e.target.value)} />
      <div className="actions"><button onClick={() => setDraft(undefined)}>{t("cancel")}</button><button className="accent" onClick={() => void store()}>{t("texts.save")}</button></div>
    </div>
  );
  return (
    <div className="read">
      {plain ? <pre>{file.text}</pre> : <Markdown text={body(file.text)} />}
      {!locked && <button className="quiet" onClick={() => setDraft(file.text)}><Icon name="file" />{t("texts.edit")}</button>}
    </div>
  );
}
