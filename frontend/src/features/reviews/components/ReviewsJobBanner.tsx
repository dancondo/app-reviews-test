import { Button } from "../../../shared/components/Button";
import { useEnqueueReviewJob, useReviewsJobSummary } from "../hooks";
import type { AppJobsSummary, SummaryJob } from "../types";

interface ReviewsJobBannerProps {
  slug:    string;
  summary: ReturnType<typeof useReviewsJobSummary>;
}

export function ReviewsJobBanner({ slug, summary }: ReviewsJobBannerProps) {
  const enqueue = useEnqueueReviewJob();

  async function handleEnqueue() {
    try {
      await enqueue.mutate(slug);
    } catch {
      // Swallowed — `enqueue.error` already holds the failure for the UI.
      // The SSE stream delivers the post-enqueue status flip on its own.
    }
  }

  if (summary.error) {
    return (
      <p className="rounded border border-error/40 bg-error/10 px-3 py-2 text-sm text-error">
        Failed to load job status: {summary.error.message}
      </p>
    );
  }

  if (summary.loading && summary.data == null) {
    return <p className="text-sm text-ink/60">Loading job status…</p>;
  }

  if (summary.data == null) return null;

  const enqueueEnabled =
    summary.data.status === "available-to-schedule" ||
    summary.data.status === "error";

  return (
    <section className="rounded border border-ink/10 bg-white px-4 py-3 flex items-center justify-between gap-4">
      <BannerBody summary={summary.data} />
      <Button
        size="sm"
        onClick={handleEnqueue}
        disabled={!enqueueEnabled || enqueue.loading}
      >
        {enqueue.loading ? "Enqueueing…" : "Enqueue scan"}
      </Button>
    </section>
  );
}

function BannerBody({ summary }: { summary: AppJobsSummary }) {
  switch (summary.status) {
    case "job-scheduled":
      return <Line label="Scan queued — starts at" job={summary.currentJob} field="startTime" />;
    case "processing":
      return <Line label="Scanning since" job={summary.currentJob} field="startTime" />;
    case "error":
      return <Line label="Last scan failed at" job={summary.previousJob} field="completedAt" />;
    case "available-to-schedule":
    default:
      if (summary.previousJob) {
        return (
          <Line
            label={`Last scan ${summary.previousJob.status} at`}
            job={summary.previousJob}
            field="completedAt"
          />
        );
      }
      return <p className="text-sm text-ink/70">No scans yet.</p>;
  }
}

function Line({
  label,
  job,
  field,
}: {
  label: string;
  job: SummaryJob | null;
  field: "startTime" | "completedAt";
}) {
  if (!job) return <p className="text-sm text-ink/70">{label} —</p>;
  const value = job[field];
  return (
    <p className="text-sm text-ink/80">
      {label} <time>{value ? new Date(value).toLocaleString() : "—"}</time>
    </p>
  );
}
