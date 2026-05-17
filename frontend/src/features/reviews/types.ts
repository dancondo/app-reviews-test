export interface Review {
  id:         number;
  externalId: string;
  appId:      number;
  author:     string;
  score:      number;
  title:      string;
  body:       string;
  version:    string;
  reviewedAt: string;   // ISO 8601
  createdAt:  string;   // ISO 8601
}

export interface ListReviewsResponse {
  reviews: Review[];
}

export type ReviewsRange = "1h" | "12h" | "24h" | "48h" | "1w" | "1m";

export interface ListReviewsParams {
  slug:    string;
  limit?:  number;
  offset?: number;
  range?:  ReviewsRange;
}

export type IngestionJobStatus =
  | "queued"
  | "processing"
  | "completed"
  | "failed"
  | "canceled";

export interface SummaryJob {
  id:          number;
  status:      IngestionJobStatus;
  startTime:   string;          // ISO 8601 — backend's job_start_time
  completedAt: string | null;
}

export type JobsSummaryStatus =
  | "available-to-schedule"
  | "job-scheduled"
  | "processing"
  | "error";

export interface AppJobsSummary {
  status:        JobsSummaryStatus;
  currentJob:    SummaryJob | null;
  previousJob:   SummaryJob | null;
  hasNewReviews: boolean;
}

export interface IngestionJob {
  id:                              number;
  appId:                           number;
  mode:                            "full_scan" | "most_recent";
  status:                          IngestionJobStatus;
  lastProcessedPage:               number;
  lastProcessedReviewExternalId?:  string;
  error?:                          string;
  jobStartTime:                    string;
  createdAt:                       string;
  updatedAt:                       string;
  startedAt:                       string | null;
  completedAt:                     string | null;
}
