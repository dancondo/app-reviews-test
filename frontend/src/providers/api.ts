const BASE_URL = "/api";

type Json = Record<string, unknown> | unknown[];

export class ApiError extends Error {
  constructor(public status: number, public body: unknown) {
    super(`api error ${status}`);
  }
}

async function request<T>(method: string, path: string, body?: Json): Promise<T> {
  const res = await fetch(`${BASE_URL}${path}`, {
    method,
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  const parsed = text ? JSON.parse(text) : null;
  if (!res.ok) throw new ApiError(res.status, parsed);
  return parsed as T;
}

export const get   = <T>(path: string)              => request<T>("GET",    path);
export const post  = <T>(path: string, body?: Json) => request<T>("POST",   path, body);
export const patch = <T>(path: string, body?: Json) => request<T>("PATCH",  path, body);
export const put   = <T>(path: string, body?: Json) => request<T>("PUT",    path, body);
export const del   = <T>(path: string)              => request<T>("DELETE", path);
