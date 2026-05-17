import { get, post } from "../../providers/api";
import type {
  AppJobsSummary,
  IngestionJob,
  ListReviewsParams,
  ListReviewsResponse,
} from "./types";

export function listReviews(params: ListReviewsParams): Promise<ListReviewsResponse> {
  const { slug, limit, offset, range } = params;
  const q = new URLSearchParams();
  if (limit  !== undefined) q.set("limit",  String(limit));
  if (offset !== undefined) q.set("offset", String(offset));
  if (range  !== undefined) q.set("range",  range);
  const qs = q.toString();
  return get<ListReviewsResponse>(`/apps/${slug}/reviews${qs ? `?${qs}` : ""}`);
}

export function getReviewsJobSummary(slug: string): Promise<AppJobsSummary> {
  return get<AppJobsSummary>(`/apps/${slug}/reviews/jobs`);
}

export function enqueueReviewJob(slug: string): Promise<IngestionJob> {
  return post<IngestionJob>(`/apps/${slug}/reviews/job`);
}
