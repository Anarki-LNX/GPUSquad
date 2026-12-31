// Which pages stand in the bar of the phone.
import type { MenuPage } from "../lib/settings";

/** What is reached without a detour. Speaking takes the place of the models: it is
 * made for the phone, and models are loaded from the overview too. */
export const firstOf = (pages: MenuPage[]): MenuPage[] =>
  (["overview", "chat", pages.includes("voice") ? "voice" : "models", "projects"] as MenuPage[]).filter((p) => pages.includes(p));
