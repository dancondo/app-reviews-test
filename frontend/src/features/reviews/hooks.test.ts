import { renderHook, waitFor, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";

import { MockEventSource } from "../../test/setup";
import * as reviewsApi from "./api";
import { useReviews, useReviewsJobSummary, useEnqueueReviewJob } from "./hooks";
import type {
  AppJobsSummary,
  IngestionJob,
  Review,
  ReviewsRange,
} from "./types";

vi.mock("./api");

const fakeReview = (overrides: Partial<Review> = {}): Review => ({
  id:         1,
  externalId: "ext-1",
  appId:      42,
  author:     "Author",
  score:      5,
  title:      "Title",
  body:       "Body",
  version:    "1.0.0",
  reviewedAt: "2026-05-17T00:00:00Z",
  createdAt:  "2026-05-17T00:00:00Z",
  ...overrides,
});

const fakeJob = (overrides: Partial<IngestionJob> = {}): IngestionJob => ({
  id:                42,
  appId:             1,
  mode:              "most_recent",
  status:            "queued",
  lastProcessedPage: 0,
  jobStartTime:      "2026-05-17T00:00:00Z",
  createdAt:         "2026-05-17T00:00:00Z",
  updatedAt:         "2026-05-17T00:00:00Z",
  startedAt:         null,
  completedAt:       null,
  ...overrides,
});

const fakeSummary: AppJobsSummary = {
  status:        "processing",
  currentJob:    {
    id:          42,
    status:      "processing",
    startTime:   "2026-05-17T00:00:00Z",
    completedAt: null,
  },
  previousJob:   null,
  hasNewReviews: false,
};

beforeEach(() => {
  vi.resetAllMocks();
});

describe("useReviews", () => {
  it("starts loading and populates data on resolve", async () => {
    const review = fakeReview();
    vi.mocked(reviewsApi.listReviews).mockResolvedValue({ reviews: [review] });

    const { result } = renderHook(() =>
      useReviews({ slug: "alpha", limit: 25, offset: 0, range: "48h" }),
    );

    expect(result.current.loading).toBe(true);
    expect(result.current.data).toEqual([]);

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.data).toEqual([review]);
    expect(reviewsApi.listReviews).toHaveBeenCalledWith({
      slug:   "alpha",
      limit:  25,
      offset: 0,
      range:  "48h",
    });
  });

  it("captures error on reject", async () => {
    const boom = new Error("down");
    vi.mocked(reviewsApi.listReviews).mockRejectedValue(boom);

    const { result } = renderHook(() => useReviews({ slug: "alpha" }));

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.error).toBe(boom);
    expect(result.current.data).toEqual([]);
  });

  it("refetches when params change", async () => {
    const first  = fakeReview({ id: 1 });
    const second = fakeReview({ id: 2 });
    vi.mocked(reviewsApi.listReviews)
      .mockResolvedValueOnce({ reviews: [first]  })
      .mockResolvedValueOnce({ reviews: [second] });

    const { result, rerender } = renderHook(
      ({ slug, range }: { slug: string; range: ReviewsRange }) =>
        useReviews({ slug, range }),
      { initialProps: { slug: "alpha", range: "48h" as ReviewsRange } },
    );

    await waitFor(() => expect(result.current.data).toEqual([first]));

    rerender({ slug: "alpha", range: "1w" });
    await waitFor(() => expect(result.current.data).toEqual([second]));
    expect(reviewsApi.listReviews).toHaveBeenCalledTimes(2);
    expect(reviewsApi.listReviews).toHaveBeenLastCalledWith({
      slug:   "alpha",
      limit:  undefined,
      offset: undefined,
      range:  "1w",
    });
  });
});

describe("useReviewsJobSummary", () => {
  it("opens an EventSource at the slug-scoped path and starts in loading state", () => {
    const { result } = renderHook(() => useReviewsJobSummary("alpha"));

    expect(MockEventSource.instances).toHaveLength(1);
    expect(MockEventSource.latest().url).toBe("/api/apps/alpha/reviews/jobs");
    expect(result.current.loading).toBe(true);
    expect(result.current.data).toBeNull();
    expect(result.current.error).toBeNull();
  });

  it("populates data on a valid message", () => {
    const { result } = renderHook(() => useReviewsJobSummary("alpha"));

    act(() => {
      MockEventSource.latest().onmessage?.(
        new MessageEvent("message", { data: JSON.stringify(fakeSummary) }),
      );
    });

    expect(result.current.data).toEqual(fakeSummary);
    expect(result.current.error).toBeNull();
    expect(result.current.loading).toBe(false);
  });

  it("sets error when payload is malformed JSON", () => {
    const { result } = renderHook(() => useReviewsJobSummary("alpha"));

    act(() => {
      MockEventSource.latest().onmessage?.(
        new MessageEvent("message", { data: "not-json{" }),
      );
    });

    expect(result.current.error).toBeInstanceOf(Error);
    expect(result.current.data).toBeNull();
  });

  it("reports a connection-loss error on transport error", () => {
    const { result } = renderHook(() => useReviewsJobSummary("alpha"));

    act(() => {
      MockEventSource.latest().onerror?.(new Event("error"));
    });

    expect(result.current.error).toEqual(
      new Error("Lost connection to job stream"),
    );
  });

  it("closes the prior stream and opens a new one when slug changes", () => {
    const { rerender } = renderHook(({ slug }) => useReviewsJobSummary(slug), {
      initialProps: { slug: "alpha" },
    });

    const first = MockEventSource.latest();
    expect(first.url).toBe("/api/apps/alpha/reviews/jobs");

    rerender({ slug: "beta" });

    expect(first.closed).toBe(true);
    expect(MockEventSource.instances).toHaveLength(2);
    expect(MockEventSource.latest().url).toBe("/api/apps/beta/reviews/jobs");
  });

  it("closes the stream on unmount", () => {
    const { unmount } = renderHook(() => useReviewsJobSummary("alpha"));
    const es = MockEventSource.latest();

    unmount();
    expect(es.closed).toBe(true);
  });
});

describe("useEnqueueReviewJob", () => {
  it("returns the job and clears loading on success", async () => {
    const job = fakeJob();
    vi.mocked(reviewsApi.enqueueReviewJob).mockResolvedValue(job);

    const { result } = renderHook(() => useEnqueueReviewJob());
    expect(result.current.loading).toBe(false);

    let returned: IngestionJob | undefined;
    await act(async () => {
      returned = await result.current.mutate("alpha");
    });

    expect(returned).toEqual(job);
    expect(result.current.loading).toBe(false);
    expect(result.current.error).toBeNull();
    expect(reviewsApi.enqueueReviewJob).toHaveBeenCalledWith("alpha");
  });

  it("re-throws and sets error on failure", async () => {
    const boom = new Error("queue full");
    vi.mocked(reviewsApi.enqueueReviewJob).mockRejectedValue(boom);

    const { result } = renderHook(() => useEnqueueReviewJob());

    let caught: unknown;
    await act(async () => {
      try {
        await result.current.mutate("alpha");
      } catch (e) {
        caught = e;
      }
    });

    expect(caught).toBe(boom);
    expect(result.current.error).toBe(boom);
    expect(result.current.loading).toBe(false);
  });
});
