import { auth } from "@/lib/auth";

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

const pendingReads = new Map<string, Promise<unknown>>();

export function http<T>(path: string, init?: RequestInit): Promise<T> {
  const token = auth.getToken();
  // Standard reads can share work while in flight. Custom requests keep their own
  // cancellation and headers, and the next read after settlement always fetches fresh data.
  if (init) {
    const method = init.method?.toUpperCase() ?? "GET";
    if (method === "GET" || method === "HEAD") return request<T>(path, token, init);
    pendingReads.clear();
    return request<T>(path, token, init).finally(() => pendingReads.clear());
  }
  const key = JSON.stringify([token, path]);
  const existing = pendingReads.get(key);
  if (existing) return existing as Promise<T>;

  const pending = request<T>(path, token).finally(() => {
    if (pendingReads.get(key) === pending) pendingReads.delete(key);
  });
  pendingReads.set(key, pending);
  return pending;
}

async function request<T>(path: string, token: string | null, init?: RequestInit): Promise<T> {
  const r = await fetch(`/api${path}`, {
    ...init,
    headers: {
      ...(init?.body ? { "Content-Type": "application/json" } : {}),
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(init?.headers as Record<string, string> | undefined),
    },
  });
  if (r.status === 401 && token && auth.getToken() === token && !path.startsWith("/auth/")) {
    auth.clearToken();
    window.location.replace("/login");
  }
  if (!r.ok) {
    const fallback = `${init?.method ?? "GET"} ${path}: ${r.status}`;
    let message = fallback;
    try {
      const payload = (await r.json()) as { error?: unknown };
      if (typeof payload.error === "string" && payload.error.trim()) {
        message = payload.error.trim();
      }
    } catch {
      // Keep the status-based fallback for empty or non-JSON error responses.
    }
    throw new ApiError(message, r.status);
  }
  if (r.status === 204) return undefined as T;
  return r.json();
}

export const post = <T>(p: string, body?: unknown) =>
  http<T>(p, { method: "POST", body: body ? JSON.stringify(body) : undefined });
