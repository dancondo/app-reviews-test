import { get, post } from "../../providers/api";
import type { App, CreateAppInput, ListAppsResponse } from "./types";

export interface ListAppsParams {
  limit?:  number;
  offset?: number;
}

export function listApps(params: ListAppsParams = {}): Promise<ListAppsResponse> {
  const q = new URLSearchParams();
  if (params.limit  !== undefined) q.set("limit",  String(params.limit));
  if (params.offset !== undefined) q.set("offset", String(params.offset));
  const qs = q.toString();
  return get<ListAppsResponse>(`/apps${qs ? `?${qs}` : ""}`);
}

export function createApp(input: CreateAppInput): Promise<App> {
  return post<App>("/apps", { ...input });
}

export function getAppBySlug(slug: string): Promise<App> {
  return get<App>(`/apps/${slug}`);
}
