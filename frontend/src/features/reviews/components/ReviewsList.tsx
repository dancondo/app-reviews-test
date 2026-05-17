import { useReviews } from "../hooks";
import type { Review } from "../types";

interface ReviewsListProps {
  slug: string;
}

export function ReviewsList({ slug }: ReviewsListProps) {
  const { data, loading, error } = useReviews({ slug, range: "48h" });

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
        No reviews in the last 48 hours.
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
