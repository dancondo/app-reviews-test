import { useCallback, useEffect, useState } from "react";
import * as reviewsApi from "./api";
import type {
  AppJobsSummary,
  IngestionJob,
  ListReviewsParams,
  Review,
} from "./types";

export function useReviews(params: ListReviewsParams) {
  const [data, setData]       = useState<Review[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError]     = useState<Error | null>(null);

  const { slug, limit, offset, range } = params;

  const fetchReviews = useCallback(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    reviewsApi
      .listReviews({ slug, limit, offset, range })
      .then((r) => { if (!cancelled) setData(r.reviews); })
      .catch((e: Error) => { if (!cancelled) setError(e); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [slug, limit, offset, range]);

  useEffect(() => {
    const cancel = fetchReviews();
    return cancel;
  }, [fetchReviews]);

  return { data, loading, error, refetch: fetchReviews };
}

export function useReviewsJobSummary(slug: string) {
  const [data, setData]       = useState<AppJobsSummary | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError]     = useState<Error | null>(null);

  const fetchSummary = useCallback(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    reviewsApi
      .getReviewsJobSummary(slug)
      .then((s) => { if (!cancelled) setData(s); })
      .catch((e: Error) => { if (!cancelled) setError(e); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [slug]);

  useEffect(() => {
    const cancel = fetchSummary();
    return cancel;
  }, [fetchSummary]);

  return { data, loading, error, refetch: fetchSummary };
}

export function useEnqueueReviewJob() {
  const [loading, setLoading] = useState(false);
  const [error, setError]     = useState<Error | null>(null);

  async function mutate(slug: string): Promise<IngestionJob> {
    setLoading(true);
    setError(null);
    try {
      return await reviewsApi.enqueueReviewJob(slug);
    } catch (e) {
      setError(e as Error);
      throw e;
    } finally {
      setLoading(false);
    }
  }

  return { mutate, loading, error };
}
