import createClient from "openapi-fetch";
import type { paths } from "./schema";
import { ApiError, responseError } from "./errors";

const PREFIX = "/api/v1";
let refreshing: Promise<void> | null = null;
const sessionChannel = () =>
  typeof BroadcastChannel !== "undefined"
    ? new BroadcastChannel("southern-code:session")
    : null;

function prepare(init: RequestInit = {}): RequestInit {
  const headers = new Headers(init.headers);
  const method = (init.method ?? "GET").toUpperCase();
  if (!["GET", "HEAD", "OPTIONS"].includes(method))
    headers.set("X-CSRF-Protection", "1");
  return { ...init, headers, credentials: "include", cache: "no-store" };
}

async function refreshSession() {
  if (refreshing) return refreshing;
  refreshing = (async () => {
    // Rotation is single-use. Web Locks coordinate ALL tabs, not just this module.
    if (typeof navigator === "undefined" || !navigator.locks)
      throw new ApiError(
        401,
        "unauthorized",
        "Войдите снова, чтобы продолжить работу.",
      );
    await navigator.locks.request("southern-code:refresh", async () => {
      // Another tab may already have rotated the cookies while we waited.
      const current = await fetch(`${PREFIX}/me`, prepare());
      if (current.ok) return;
      if (current.status !== 401) throw await responseError(current);
      const response = await fetch(
        `${PREFIX}/auth/refresh`,
        prepare({ method: "POST" }),
      );
      if (!response.ok) throw await responseError(response);
    });
  })().finally(() => {
    refreshing = null;
  });
  return refreshing;
}

export async function request(path: string, init: RequestInit = {}) {
  if (!path.startsWith("/api/v1/") && path !== "/healthz")
    throw new Error("Недопустимый адрес API.");
  const isAuth = /^\/api\/v1\/auth\/(login|refresh|logout)(?:$|\?)/.test(path);
  let response = await fetch(path, prepare(init));
  if (response.status === 401 && !isAuth) {
    try {
      await refreshSession();
    } catch (error) {
      if (
        error instanceof ApiError &&
        error.status === 401 &&
        typeof window !== "undefined"
      )
        window.dispatchEvent(new Event("southern-code:session-expired"));
      throw error;
    }
    response = await fetch(path, prepare(init));
    if (response.status === 401 && typeof window !== "undefined")
      window.dispatchEvent(new Event("southern-code:session-expired"));
  }
  if (!response.ok) throw await responseError(response);
  return response;
}
export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await request(
    path.startsWith("/api/") || path === "/healthz" ? path : `${PREFIX}${path}`,
    init,
  );
  return response.status === 204
    ? (undefined as T)
    : (response.json() as Promise<T>);
}
export const json = (method: string, body?: unknown): RequestInit => ({
  method,
  ...(body === undefined
    ? {}
    : {
        body: JSON.stringify(body),
        headers: { "Content-Type": "application/json" },
      }),
});
// Generated OpenAPI client is available for endpoints needing inferred request/response types.
export const typedClient = createClient<paths>({
  baseUrl:
    typeof window === "undefined" ? "http://localhost" : window.location.origin,
  fetch: async (input) => {
    const url = new URL(input.url);
    return request(`${url.pathname}${url.search}`, {
      method: input.method,
      headers: input.headers,
      body: ["GET", "HEAD"].includes(input.method)
        ? undefined
        : await input.blob(),
      signal: input.signal,
    });
  },
});
export function broadcastSessionChange() {
  const channel = sessionChannel();
  channel?.postMessage("changed");
  channel?.close();
}
export { ApiError, errorMessage } from "./errors";
