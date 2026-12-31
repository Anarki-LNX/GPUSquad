// Requests to the server and a hook for lists. An address that does not exist
// yet is reported as "missing", so that pages can say so honestly.
import { useCallback, useEffect, useState } from "react";
import { createStore } from "./store";

/** Error with the key from the server, translated as error.<key>. */
export class ApiError extends Error {
  constructor(readonly key: string, readonly status: number) { super(key); }
}

/** Text key of the last problem, shown as a short message. */
export const notice = createStore<{ key: string; at: number }>({ key: "", at: 0 });
/** Called when the server no longer knows the login. */
export const onUnauthorized = { run: () => {} };

/** Sends a request to /api/v1. Throws ApiError. */
export async function api<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
  let r: Response;
  try {
    r = await fetch(`/api/v1/${path}`, { method, ...(body === undefined ? {} : { body: JSON.stringify(body), headers: { "Content-Type": "application/json" } }) });
  } catch {
    throw new ApiError("offline", 0);
  }
  const text = await r.text();
  let data: unknown;
  try { data = text ? JSON.parse(text) : undefined; } catch { data = undefined; }
  if (!r.ok) {
    if (r.status === 401 && path !== "login") onUnauthorized.run();
    throw new ApiError((data as { error?: string } | undefined)?.error ?? (r.status >= 500 ? "offline" : "unknown"), r.status);
  }
  return data as T;
}

/** Runs a request and shows problems as a message. Returns undefined on failure. */
export async function attempt<T>(request: Promise<T>): Promise<T | undefined> {
  try {
    return await request;
  } catch (e) {
    notice.set({ key: `error.${e instanceof ApiError ? e.key : "unknown"}`, at: Date.now() });
    return undefined;
  }
}

export interface Resource<T> { data: T | undefined; missing: boolean; error: string; reload: () => void }

/** Loads path and keeps it until it changes. null loads nothing. */
export function useResource<T>(path: string | null): Resource<T> {
  const [state, setState] = useState<{ path: string | null; data?: T; missing: boolean; error: string }>({ path, missing: false, error: "" });
  const [round, setRound] = useState(0);
  useEffect(() => {
    if (path === null) return;
    let live = true;
    api<T>("GET", path).then(
      (data) => live && setState({ path, data, missing: false, error: "" }),
      (e: unknown) => live && setState({ path, missing: e instanceof ApiError && (e.status === 404 || e.status === 405 || e.status === 501), error: e instanceof ApiError ? e.key : "unknown" }),
    );
    return () => { live = false; };
  }, [path, round]);
  const reload = useCallback(() => setRound((n) => n + 1), []);
  return { data: state.path === path ? state.data : undefined, missing: state.path === path && state.missing, error: state.path === path ? state.error : "", reload };
}

/** Reads a stream of server-sent events from any request. */
export async function readEvents(response: Response, onEvent: (type: string, data: Record<string, unknown>) => void): Promise<void> {
  const reader = response.body!.pipeThrough(new TextDecoderStream()).getReader();
  let rest = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) return;
    rest += value;
    const parts = rest.split("\n\n");
    rest = parts.pop()!;
    for (const part of parts) {
      let type = "message";
      const data: string[] = [];
      for (const line of part.split("\n")) {
        if (line.startsWith("event:")) type = line.slice(6).trim();
        else if (line.startsWith("data:")) data.push(line.slice(5).trimStart());
      }
      if (data.length) onEvent(type, JSON.parse(data.join("\n")) as Record<string, unknown>);
    }
  }
}
