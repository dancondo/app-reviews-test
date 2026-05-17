import { useState } from "react";
import { useReviews } from "../hooks";
import type { AppJobsSummary, Review, ReviewsRange } from "../types";
import { Button } from "../../../shared/components/Button";

interface ReviewsListProps {
  slug:    string;
  summary: AppJobsSummary | null;
}

const RANGE_OPTIONS: { value: ReviewsRange; label: string }[] = [
  { value: "1h",  label: "Last hour"     },
  { value: "12h", label: "Last 12 hours" },
  { value: "24h", label: "Last 24 hours" },
  { value: "48h", label: "Last 48 hours" },
  { value: "1w",  label: "Last week"     },
  { value: "1m",  label: "Last month"    },
];

const RANGE_EMPTY_SUFFIX: Record<ReviewsRange, string> = {
  "1h":  "hour",
  "12h": "12 hours",
  "24h": "24 hours",
  "48h": "48 hours",
  "1w":  "week",
  "1m":  "month",
};

export function ReviewsList({ slug, summary }: ReviewsListProps) {
  const [range, setRange] = useState<ReviewsRange>("48h");
  const { data, loading, error, refetch } = useReviews({ slug, range });
  const [acknowledgedJobId, setAcknowledgedJobId] = useState<number | null>(null);

  const previousJobId = summary?.previousJob?.id ?? null;
  const showNewReviews =
    summary?.hasNewReviews === true &&
    previousJobId !== null &&
    acknowledgedJobId !== previousJobId;

  function handleReload() {
    if (showNewReviews) setAcknowledgedJobId(previousJobId);
    refetch();
  }

  const buttonLabel = loading
    ? (showNewReviews ? "Fetching…" : "Reloading…")
    : (showNewReviews ? "Fetch New Reviews" : "Reload");

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-end gap-2">
        <label htmlFor="reviews-range" className="text-sm text-ink/60">
          Range
        </label>
        <select
          id="reviews-range"
          value={range}
          onChange={(e) => setRange(e.target.value as ReviewsRange)}
          className="rounded border border-ink/10 bg-white px-2 py-1 text-sm text-ink"
        >
          {RANGE_OPTIONS.map((o) => (
            <option key={o.value} value={o.value}>{o.label}</option>
          ))}
        </select>
        <Button
          variant={showNewReviews ? "primary" : "outline"}
          size="sm"
          onClick={handleReload}
          disabled={loading}
        >
          {buttonLabel}
        </Button>
      </div>
      <ReviewsBody data={data} loading={loading} error={error} range={range} />
    </div>
  );
}

function ReviewsBody({
  data,
  loading,
  error,
  range,
}: {
  data:    Review[];
  loading: boolean;
  error:   Error | null;
  range:   ReviewsRange;
}) {
  if (error) {
    return (
      <p className="rounded border border-error/40 bg-error/10 px-3 py-2 text-sm text-error">
        Failed to load reviews: {error.message}
      </p>
    );
  }

  if (loading && data.length === 0) {
    return <p className="text-sm text-ink/60">Loading reviews…</p>;
  }

  if (!loading && data.length === 0) {
    return (
      <p className="rounded border border-ink/10 bg-white px-3 py-6 text-center text-sm text-ink/60">
        No reviews in the last {RANGE_EMPTY_SUFFIX[range]}.
      </p>
    );
  }

  return (
    <ul className="space-y-3">
      {data.map((review) => (
        <li key={review.id}>
          <ReviewCard review={review} />
        </li>
      ))}
    </ul>
  );
}

function ReviewCard({ review }: { review: Review }) {
  return (
    <article className="rounded border border-ink/10 bg-white px-4 py-3 space-y-2">
      <header className="flex items-baseline justify-between gap-3">
        <div className="min-w-0">
          <p className="truncate font-medium text-ink">{review.title}</p>
          <p className="truncate text-xs text-ink/60">
            {review.author} · v{review.version} ·{" "}
            {new Date(review.reviewedAt).toLocaleString()}
          </p>
        </div>
        <Score value={review.score} />
      </header>
      <p className="whitespace-pre-line text-sm text-ink/90">{review.body}</p>
    </article>
  );
}

function Score({ value }: { value: number }) {
  const filled = Math.max(0, Math.min(5, Math.round(value)));
  return (
    <span
      className="shrink-0 text-sm text-primary"
      aria-label={`${filled} out of 5`}
      title={`${filled} / 5`}
    >
      {"★".repeat(filled)}
      <span className="text-ink/20">{"★".repeat(5 - filled)}</span>
    </span>
  );
}
