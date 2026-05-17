import { useParams } from "react-router-dom";
import { AppInfo } from "../features/apps/components/AppInfo";
import { useReviewsJobSummary } from "../features/reviews/hooks";
import { ReviewsJobBanner } from "../features/reviews/components/ReviewsJobBanner";
import { ReviewsList } from "../features/reviews/components/ReviewsList";

export function AppsReviewPage() {
  const { slug = "" } = useParams<{ slug: string }>();
  const summary = useReviewsJobSummary(slug);

  if (!slug) {
    return (
      <main className="min-h-screen bg-light text-ink">
        <div className="mx-auto max-w-4xl px-6 py-10">
          <p className="text-sm text-error">Missing app slug in URL.</p>
        </div>
      </main>
    );
  }

  return (
    <main className="min-h-screen bg-light text-ink">
      <div className="mx-auto max-w-4xl px-6 py-10 space-y-6">
        <AppInfo slug={slug} />
        <ReviewsJobBanner slug={slug} summary={summary} />
        <section className="space-y-4">
          <h2 className="text-xl font-semibold text-ink">Recent reviews</h2>
          <ReviewsList slug={slug} summary={summary.data} />
        </section>
      </div>
    </main>
  );
}
