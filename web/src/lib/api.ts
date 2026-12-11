import type { ApiErrors } from "./types";

export type ApiResult<T> =
  | { ok: true; status: number; data: T }
  | { ok: false; status: number; error: ApiErrors };

/** Sends JSON to our own API (same origin only) and never throws. */
export async function api<T>(
  method: "GET" | "POST" | "PUT" | "DELETE",
  path: `/api/${string}`,
  body?: unknown,
  token?: string,
): Promise<ApiResult<T>> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (token) headers["Authorization"] = `Bearer ${token}`;
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      credentials: "same-origin",
      cache: "no-store",
    });
  } catch {
    return { ok: false, status: 0, error: { error: "We couldn't reach the server. Check your connection and try again." } };
  }
  let data: unknown = {};
  try {
    data = await res.json();
  } catch {
    // An empty or non-JSON answer: fall through with {}.
  }
  if (res.ok) return { ok: true, status: res.status, data: data as T };
  if (res.status === 429) {
    return { ok: false, status: 429, error: { error: "Too many tries. Please wait a minute and try again." } };
  }
  return { ok: false, status: res.status, error: (data ?? {}) as ApiErrors };
}

/** Reads "#token=…" from the address, then removes it so it isn't left in history. */
export function takeHashToken(): string {
  const m = /^#token=([A-Za-z0-9._~-]{10,512})$/.exec(location.hash);
  if (location.hash) history.replaceState(null, "", location.pathname + location.search);
  return m ? m[1] : "";
}

/**
 * Paystack's own pages are the only places we send anyone to pay or manage a card:
 * checkout on checkout.paystack.com; the card/cancel page on paystack.com or one of its
 * subdomains (the API checks the same before handing out the link).
 */
export function isPaystackURL(url: string, kind: "checkout" | "manage"): boolean {
  try {
    const u = new URL(url);
    if (u.protocol !== "https:" || u.username || u.password || u.port) return false;
    if (kind === "checkout") return u.hostname === "checkout.paystack.com";
    return u.hostname === "paystack.com" || u.hostname.endsWith(".paystack.com");
  } catch {
    return false;
  }
}
