// The list beside a page. With room it stands there. On a phone a bar on top names
// what is open, and the list comes from below.
import { useState, type ReactNode } from "react";
import { Icon } from "../lib/icons";
import { useWide } from "../lib/wide";
import { Sheet } from "./Sheet";

export function Drawer({ label, title, action, children }: { label: string; title: string; action?: ReactNode; children: ReactNode }) {
  const wide = useWide();
  const [open, setOpen] = useState(false);
  if (wide) return <aside aria-label={label}>{children}</aside>;
  // Choosing something closes the list, the second button of a row does not.
  const chosen = (el: Element) => el.closest("li button:first-child, aside > button") !== null;
  return (
    <>
      <header className="bar-top"><button className="quiet" aria-haspopup="dialog" onClick={() => setOpen(true)}><Icon name="list" /><b>{title}</b></button>{action}</header>
      {open && <Sheet title={label} tall onClose={() => setOpen(false)}><aside onClick={(e) => { if (chosen(e.target as Element)) setOpen(false); }}>{children}</aside></Sheet>}
    </>
  );
}
