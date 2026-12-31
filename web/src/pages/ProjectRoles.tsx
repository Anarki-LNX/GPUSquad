// Who works in a project: one model for each role. What is not chosen here
// follows the choice for all projects.
import type { ReactNode } from "react";
import { api, attempt, useResource } from "../lib/api";
import { nameOf, server } from "../lib/server";
import { useText } from "../lib/settings";
import { useStore } from "../lib/store";

export const roles = ["manager", "worker", "reviewer"] as const;
export type Role = (typeof roles)[number];
type Chosen = Record<string, Partial<Record<Role, string>>>;
interface Source { id: string; name: string; model: string }

/** The choices and what comes out of them for one project; "" stands for all projects. */
export function useRoles(project: string, external: boolean) {
  const t = useText();
  const state = useStore(server, (s) => s.state)!;
  const chosen = useResource<Chosen>("roles");
  const sources = useResource<Source[]>("sources");
  const loaded = state.loaded.map((l) => `model:${l.modelId}`);
  const installed = state.models.filter((m) => m.installed).map((m) => `model:${m.id}`);
  const remote = external ? (sources.data ?? []).map((s) => `source:${s.id}`) : [];
  const label = (brain: string) => {
    if (brain === "none") return t("roles.nobody");
    const [kind = "", ...rest] = brain.split(":");
    const id = rest.join(":");
    return kind === "source" ? (sources.data?.find((s) => String(s.id) === id)?.name ?? t("unknown")) : nameOf(state, id);
  };
  const own = (role: Role) => chosen.data?.[project]?.[role] ?? "";
  const general = (role: Role) => chosen.data?.[""]?.[role] || (role === "reviewer" ? "none" : (loaded[0] ?? ""));
  const brainOf = (role: Role) => own(role) || (project ? general(role) : role === "reviewer" ? "none" : (loaded[0] ?? ""));
  return { loaded, installed, remote, label, own, general, brainOf, ready: chosen.data !== null && chosen.data !== undefined, reload: chosen.reload };
}

export type Roles = ReturnType<typeof useRoles>;

export function RolePicks({ project, external, roles: r, children }: { project: string; external: boolean; roles: Roles; children?: ReactNode }) {
  const t = useText();
  const set = (role: Role, brain: string) => void attempt(api("PUT", "roles", { project, role, brain })).then(r.reload);
  const place = (brain: string) => {
    if (brain === "none") return t("roles.selfCheck");
    if (!brain) return t("roles.noModel");
    if (brain.startsWith("source:")) return t(external ? "roles.external" : "roles.notAllowed");
    return t(r.loaded.includes(brain) ? "roles.here" : "roles.notLoaded");
  };
  return (
    <section className="panel picks">
      {roles.map((role) => {
        const own = r.own(role);
        const now = r.brainOf(role);
        const known = [...r.installed, ...r.remote];
        const standard = project ? r.general(role) : role === "reviewer" ? "none" : (r.loaded[0] ?? "");
        return (
          <label key={role} className="pick"><span>{t(`roles.${role}`)}</span>
            <select value={own} onChange={(e) => set(role, e.target.value)}>
              <option value="">{t(project ? "roles.likeAll" : "roles.auto", { name: standard ? r.label(standard) : t("roles.noModel") })}</option>
              {role === "reviewer" && <option value="none">{t("roles.nobody")}</option>}
              {r.installed.length > 0 && <optgroup label={t("chat.here")}>{r.installed.map((b) => <option key={b} value={b}>{r.label(b)}{r.loaded.includes(b) ? "" : ` (${t("roles.notLoaded")})`}</option>)}</optgroup>}
              {r.remote.length > 0 && <optgroup label={t("chat.byKey")}>{r.remote.map((b) => <option key={b} value={b}>{r.label(b)}</option>)}</optgroup>}
              {own && own !== "none" && !known.includes(own) && <option value={own}>{r.label(own)}</option>}
            </select>
            <small data-bad={!now || (now.startsWith("model:") && !r.loaded.includes(now)) || (now.startsWith("source:") && !external)}>{place(now)}</small>
          </label>
        );
      })}
      {children}
    </section>
  );
}
