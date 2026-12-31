// Keeps a mistake on one page from emptying the whole window: menu and all
// other pages go on.
import { Component, type ReactNode } from "react";
import { settings, translate } from "./settings";

export class Boundary extends Component<{ children: ReactNode }, { broken: boolean }> {
  state = { broken: false };
  static getDerivedStateFromError() { return { broken: true }; }
  render() {
    if (!this.state.broken) return this.props.children;
    const t = (key: string) => translate(settings.get().lang, key);
    return (
      <div className="empty" role="alert">
        <h2>{t("crash.title")}</h2><p>{t("crash.text")}</p>
        <button className="accent" onClick={() => location.reload()}>{t("crash.reload")}</button>
      </div>
    );
  }
}
