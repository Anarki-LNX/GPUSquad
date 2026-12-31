// A page that slides over the others from below. The back gesture of the phone,
// Escape and a tap beside it close it.
import { useEffect, useRef, type ReactNode } from "react";
import { Icon } from "../lib/icons";
import { useText } from "../lib/settings";

export function Sheet({ title, tall, onClose, children }: { title: string; tall?: boolean; onClose: () => void; children: ReactNode }) {
  const t = useText();
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => dialog.current?.showModal(), []);
  return (
    <dialog ref={dialog} className="from-below" data-tall={tall} aria-label={title} onClose={(e) => e.target === dialog.current && onClose()} onClick={(e) => { if (e.target === dialog.current) dialog.current.close(); }}>
      <header><h2>{title}</h2><button className="quiet" aria-label={t("close")} onClick={() => dialog.current?.close()}><Icon name="close" /></button></header>
      <div className="inside">{children}</div>
    </dialog>
  );
}
