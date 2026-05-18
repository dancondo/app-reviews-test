package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"runway/backend/internal/modules/apps"
	"runway/backend/internal/modules/reviews"
)

type fakeReviewsService struct {
	enqueueFn        func(ctx context.Context, appID int64, startAt time.Time) (*reviews.IngestionJob, bool, error)
	getSummaryFn     func(ctx context.Context, appID int64) (*reviews.AppJobsSummary, error)
	getRecentFn      func(ctx context.Context, appID int64, count, offset int, rng reviews.RecentRange) ([]reviews.Review, error)
	// countByAppFn drives StreamAppJobsSummary's per-stream baseline (the
	// first call, captured when the stream opens) plus one refresh each
	// time previousJob.id transitions to a new value. Tests typically
	// branch on the call counter (countCalls) to return successive values.
	countByAppFn     func(ctx context.Context, appID int64, callIdx int) (int64, error)
	countCalls       int
	enqueueCalled    bool
	enqueueCallAppID int64
	summaryCallApp   int64
	listCall         struct {
		appID  int64
		count  int
		offset int
		rng    reviews.RecentRange
	}
}

func (f *fakeReviewsService) EnqueueScan(ctx context.Context, appID int64, startAt time.Time) (*reviews.IngestionJob, bool, error) {
	f.enqueueCalled = true
	f.enqueueCallAppID = appID
	if f.enqueueFn == nil {
		return nil, false, nil
	}
	return f.enqueueFn(ctx, appID, startAt)
}

func (f *fakeReviewsService) GetAppJobsSummary(ctx context.Context, appID int64) (*reviews.AppJobsSummary, error) {
	f.summaryCallApp = appID
	if f.getSummaryFn == nil {
		return &reviews.AppJobsSummary{Status: reviews.JobsSummaryStatusAvailableToSchedule}, nil
	}
	return f.getSummaryFn(ctx, appID)
}

func (f *fakeReviewsService) GetRecentReviewsByAppID(ctx context.Context, appID int64, count, offset int, rng reviews.RecentRange) ([]reviews.Review, error) {
	f.listCall.appID = appID
	f.listCall.count = count
	f.listCall.offset = offset
	f.listCall.rng = rng
	if f.getRecentFn == nil {
		return []reviews.Review{}, nil
	}
	return f.getRecentFn(ctx, appID, count, offset, rng)
}

func (f *fakeReviewsService) CountReviewsByAppID(ctx context.Context, appID int64) (int64, error) {
	idx := f.countCalls
	f.countCalls++
	if f.countByAppFn == nil {
		return 0, nil
	}
	return f.countByAppFn(ctx, appID, idx)
}

func (f *fakeReviewsService) CreateReview(context.Context, reviews.CreateReviewInput) (*reviews.Review, error) {
	return nil, nil
}
func (f *fakeReviewsService) FetchReviewsFromProvider(context.Context, apps.Provider, string, int) ([]reviews.Review, int, int, error) {
	return nil, 0, 0, nil
}
func (f *fakeReviewsService) ProcessJob(context.Context, *reviews.IngestionJob) error {
	return nil
}

type fakeAppsService struct {
	getBySlugFn func(ctx context.Context, slug string) (*apps.App, error)
	calledSlug  string
}

func (f *fakeAppsService) GetAppBySlug(ctx context.Context, slug string) (*apps.App, error) {
	f.calledSlug = slug
	if f.getBySlugFn == nil {
		return nil, nil
	}
	return f.getBySlugFn(ctx, slug)
}

func (f *fakeAppsService) GetAllApps(context.Context, int, int) ([]apps.App, error) {
	return nil, nil
}
func (f *fakeAppsService) GetAppByID(context.Context, int64) (*apps.App, error) { return nil, nil }
func (f *fakeAppsService) GetAppByExternalID(context.Context, apps.Provider, string) (*apps.App, error) {
	return nil, nil
}
func (f *fakeAppsService) CreateApp(context.Context, string, string, apps.Provider) (*apps.App, error) {
	return nil, nil
}

func newHandler(rsvc *fakeReviewsService, asvc *fakeAppsService) *Handler {
	return &Handler{
		reviewsService: rsvc,
		appsService:    asvc,
		now: func() time.Time {
			return time.Date(2026, 5, 17, 12, 0, 0, 0, time.UTC)
		},
		jobsStreamPoll:      jobsStreamPollInterval,
		jobsStreamKeepalive: jobsStreamKeepalive,
	}
}

func newRouterForTest(h *Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/apps/{slug}/reviews/job", h.EnqueueScan)
	mux.HandleFunc("GET /api/apps/{slug}/reviews/jobs", h.StreamAppJobsSummary)
	mux.HandleFunc("GET /api/apps/{slug}/reviews", h.ListReviews)
	return mux
}

func do(t *testing.T, mux http.Handler, method, target string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, body)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

func decodeBody(t *testing.T, rr *httptest.ResponseRecorder, into any) {
	t.Helper()
	if err := json.Unmarshal(rr.Body.Bytes(), into); err != nil {
		t.Fatalf("decode body: %v (body=%q)", err, rr.Body.String())
	}
}

// sseStream is a thin wrapper around the response body of a live SSE
// connection. Tests use it to read framed events one at a time and tear the
// stream down cleanly via Close.
type sseStream struct {
	res    *http.Response
	reader *bufio.Reader
	cancel context.CancelFunc
}

func (s *sseStream) Close() {
	s.cancel()
	_ = s.res.Body.Close()
}

// next reads forward until the next `data: ...` frame and returns the payload
// (the bytes after `data: ` and before the terminating newline). Comment
// frames (`: keepalive`) and blank lines are skipped.
func (s *sseStream) next(t *testing.T) string {
	t.Helper()
	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read SSE frame: %v", err)
		}
		if strings.HasPrefix(line, "data: ") {
			return strings.TrimRight(strings.TrimPrefix(line, "data: "), "\n")
		}
	}
}

func openSSE(t *testing.T, srv *httptest.Server, target string) *sseStream {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+target, nil)
	if err != nil {
		cancel()
		t.Fatalf("build request: %v", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatalf("open SSE: %v", err)
	}
	if got := res.Header.Get("Content-Type"); got != "text/event-stream" {
		_ = res.Body.Close()
		cancel()
		t.Fatalf("Content-Type = %q, want text/event-stream (status=%d)", got, res.StatusCode)
	}
	return &sseStream{res: res, reader: bufio.NewReader(res.Body), cancel: cancel}
}

func appFixture() *apps.App {
	return &apps.App{ID: 7, Slug: "apple-389801252", Name: "Instagram", Provider: apps.ProviderApple, ExternalID: "389801252"}
}

func jobFixture() *reviews.IngestionJob {
	return &reviews.IngestionJob{
		ID:           42,
		AppID:        7,
		Mode:         reviews.IngestionJobModeFullScan,
		Status:       reviews.IngestionJobStatusQueued,
		JobStartTime: time.Date(2026, 5, 17, 12, 0, 0, 0, time.UTC),
		CreatedAt:    time.Date(2026, 5, 17, 12, 0, 0, 0, time.UTC),
		UpdatedAt:    time.Date(2026, 5, 17, 12, 0, 0, 0, time.UTC),
	}
}

func TestHandler(t *testing.T) {
	app := appFixture()

	t.Run("EnqueueScan_new_returns201", func(t *testing.T) {
		rsvc := &fakeReviewsService{
			enqueueFn: func(_ context.Context, _ int64, _ time.Time) (*reviews.IngestionJob, bool, error) {
				return jobFixture(), false, nil
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodPost, "/api/apps/apple-389801252/reviews/job", nil)

		if rr.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body=%s", rr.Code, rr.Body.String())
		}
		if got := rr.Header().Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		var body JobResponse
		decodeBody(t, rr, &body)
		if body.ID != 42 {
			t.Errorf("job.id = %d, want 42", body.ID)
		}
		if !rsvc.enqueueCalled || rsvc.enqueueCallAppID != 7 {
			t.Errorf("EnqueueScan called=%t appID=%d, want true, 7", rsvc.enqueueCalled, rsvc.enqueueCallAppID)
		}
	})

	t.Run("EnqueueScan_alreadyActive_returns200", func(t *testing.T) {
		rsvc := &fakeReviewsService{
			enqueueFn: func(_ context.Context, _ int64, _ time.Time) (*reviews.IngestionJob, bool, error) {
				return jobFixture(), true, nil
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodPost, "/api/apps/apple-389801252/reviews/job", nil)

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
		var body JobResponse
		decodeBody(t, rr, &body)
		if body.ID != 42 {
			t.Errorf("job.id = %d, want 42", body.ID)
		}
	})

	t.Run("EnqueueScan_appNotFound_returns404", func(t *testing.T) {
		rsvc := &fakeReviewsService{}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return nil, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodPost, "/api/apps/missing/reviews/job", nil)

		if rr.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rr.Code)
		}
		if rsvc.enqueueCalled {
			t.Errorf("EnqueueScan should not have been called")
		}
	})

	t.Run("EnqueueScan_serviceError_returns500", func(t *testing.T) {
		rsvc := &fakeReviewsService{
			enqueueFn: func(context.Context, int64, time.Time) (*reviews.IngestionJob, bool, error) {
				return nil, false, errors.New("boom")
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodPost, "/api/apps/apple-389801252/reviews/job", nil)

		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rr.Code)
		}
	})

	t.Run("StreamAppJobsSummary_availableToSchedule", func(t *testing.T) {
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				return &reviews.AppJobsSummary{Status: reviews.JobsSummaryStatusAvailableToSchedule}, nil
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		srv := httptest.NewServer(newRouterForTest(newHandler(rsvc, asvc)))
		defer srv.Close()

		stream := openSSE(t, srv, "/api/apps/apple-389801252/reviews/jobs")
		defer stream.Close()

		var body AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &body); err != nil {
			t.Fatalf("decode frame: %v", err)
		}
		if body.Status != "available-to-schedule" {
			t.Errorf("status = %q, want available-to-schedule", body.Status)
		}
		if body.CurrentJob != nil || body.PreviousJob != nil {
			t.Errorf("expected both jobs nil; got current=%+v previous=%+v", body.CurrentJob, body.PreviousJob)
		}
		if rsvc.summaryCallApp != 7 {
			t.Errorf("summary called with appID=%d, want 7", rsvc.summaryCallApp)
		}
	})

	t.Run("StreamAppJobsSummary_jobScheduled_withCurrentJob", func(t *testing.T) {
		current := jobFixture()
		current.Status = reviews.IngestionJobStatusQueued
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				return &reviews.AppJobsSummary{
					Status:     reviews.JobsSummaryStatusJobScheduled,
					CurrentJob: current,
				}, nil
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		srv := httptest.NewServer(newRouterForTest(newHandler(rsvc, asvc)))
		defer srv.Close()

		stream := openSSE(t, srv, "/api/apps/apple-389801252/reviews/jobs")
		defer stream.Close()

		var body AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &body); err != nil {
			t.Fatalf("decode frame: %v", err)
		}
		if body.Status != "job-scheduled" {
			t.Errorf("status = %q, want job-scheduled", body.Status)
		}
		if body.CurrentJob == nil || body.CurrentJob.ID != current.ID || body.CurrentJob.Status != "queued" {
			t.Errorf("currentJob = %+v, want id=%d status=queued", body.CurrentJob, current.ID)
		}
		if body.PreviousJob != nil {
			t.Errorf("previousJob = %+v, want nil", body.PreviousJob)
		}
	})

	t.Run("StreamAppJobsSummary_processing_currentJobAndPrevious", func(t *testing.T) {
		current := jobFixture()
		current.Status = reviews.IngestionJobStatusProcessing
		completed := time.Date(2026, 5, 17, 10, 0, 0, 0, time.UTC)
		previous := &reviews.IngestionJob{
			ID:           41,
			AppID:        7,
			Status:       reviews.IngestionJobStatusCompleted,
			JobStartTime: time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC),
			CompletedAt:  &completed,
		}
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				return &reviews.AppJobsSummary{
					Status:      reviews.JobsSummaryStatusProcessing,
					CurrentJob:  current,
					PreviousJob: previous,
				}, nil
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		srv := httptest.NewServer(newRouterForTest(newHandler(rsvc, asvc)))
		defer srv.Close()

		stream := openSSE(t, srv, "/api/apps/apple-389801252/reviews/jobs")
		defer stream.Close()

		var body AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &body); err != nil {
			t.Fatalf("decode frame: %v", err)
		}
		if body.Status != "processing" {
			t.Errorf("status = %q, want processing", body.Status)
		}
		if body.CurrentJob == nil || body.CurrentJob.Status != "processing" {
			t.Errorf("currentJob = %+v, want status=processing", body.CurrentJob)
		}
		if body.PreviousJob == nil || body.PreviousJob.Status != "completed" {
			t.Errorf("previousJob = %+v, want status=completed", body.PreviousJob)
		}
		if body.PreviousJob != nil && (body.PreviousJob.CompletedAt == nil || !body.PreviousJob.CompletedAt.Equal(completed)) {
			t.Errorf("previousJob.completedAt = %v, want %v", body.PreviousJob.CompletedAt, completed)
		}
	})

	t.Run("StreamAppJobsSummary_error_priorFailed", func(t *testing.T) {
		previous := &reviews.IngestionJob{
			ID:     41,
			AppID:  7,
			Status: reviews.IngestionJobStatusFailed,
		}
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				return &reviews.AppJobsSummary{
					Status:      reviews.JobsSummaryStatusError,
					PreviousJob: previous,
				}, nil
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		srv := httptest.NewServer(newRouterForTest(newHandler(rsvc, asvc)))
		defer srv.Close()

		stream := openSSE(t, srv, "/api/apps/apple-389801252/reviews/jobs")
		defer stream.Close()

		var body AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &body); err != nil {
			t.Fatalf("decode frame: %v", err)
		}
		if body.Status != "error" {
			t.Errorf("status = %q, want error", body.Status)
		}
		if body.CurrentJob != nil {
			t.Errorf("currentJob = %+v, want nil", body.CurrentJob)
		}
		if body.PreviousJob == nil || body.PreviousJob.Status != "failed" {
			t.Errorf("previousJob = %+v, want status=failed", body.PreviousJob)
		}
	})

	t.Run("StreamAppJobsSummary_emitsOnlyOnChange", func(t *testing.T) {
		current := jobFixture()
		current.Status = reviews.IngestionJobStatusQueued
		summaries := []*reviews.AppJobsSummary{
			{Status: reviews.JobsSummaryStatusAvailableToSchedule},
			{Status: reviews.JobsSummaryStatusAvailableToSchedule},
			{Status: reviews.JobsSummaryStatusJobScheduled, CurrentJob: current},
		}
		var calls int32
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				i := int(atomic.AddInt32(&calls, 1)) - 1
				if i >= len(summaries) {
					i = len(summaries) - 1
				}
				return summaries[i], nil
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		h := newHandler(rsvc, asvc)
		h.jobsStreamPoll = 5 * time.Millisecond
		h.jobsStreamKeepalive = 1 * time.Hour // suppress keepalive frames

		srv := httptest.NewServer(newRouterForTest(h))
		defer srv.Close()

		stream := openSSE(t, srv, "/api/apps/apple-389801252/reviews/jobs")
		defer stream.Close()

		var first AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &first); err != nil {
			t.Fatalf("decode first frame: %v", err)
		}
		if first.Status != "available-to-schedule" {
			t.Errorf("first.status = %q, want available-to-schedule", first.Status)
		}

		// Second frame should skip the duplicate available-to-schedule
		// summary and surface the next distinct payload (job-scheduled).
		var second AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &second); err != nil {
			t.Fatalf("decode second frame: %v", err)
		}
		if second.Status != "job-scheduled" {
			t.Errorf("second.status = %q, want job-scheduled", second.Status)
		}
	})

	t.Run("StreamAppJobsSummary_appNotFound_returns404", func(t *testing.T) {
		rsvc := &fakeReviewsService{}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return nil, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/missing/reviews/jobs", nil)

		if rr.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rr.Code)
		}
	})

	t.Run("StreamAppJobsSummary_serviceError_returns500", func(t *testing.T) {
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				return nil, errors.New("boom")
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/apple-389801252/reviews/jobs", nil)

		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rr.Code)
		}
	})

	t.Run("StreamAppJobsSummary_baselineCountFailure_returns500", func(t *testing.T) {
		rsvc := &fakeReviewsService{
			countByAppFn: func(context.Context, int64, int) (int64, error) {
				return 0, errors.New("count boom")
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/apple-389801252/reviews/jobs", nil)

		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rr.Code)
		}
		if got := rr.Header().Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json (error path runs before SSE framing)", got)
		}
	})

	t.Run("StreamAppJobsSummary_hasNewReviews_initialFrameFalse", func(t *testing.T) {
		completedJob := jobFixture()
		completedJob.Status = reviews.IngestionJobStatusCompleted
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				return &reviews.AppJobsSummary{
					Status:      reviews.JobsSummaryStatusAvailableToSchedule,
					PreviousJob: completedJob,
				}, nil
			},
			countByAppFn: func(context.Context, int64, int) (int64, error) { return 10, nil },
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		srv := httptest.NewServer(newRouterForTest(newHandler(rsvc, asvc)))
		defer srv.Close()

		stream := openSSE(t, srv, "/api/apps/apple-389801252/reviews/jobs")
		defer stream.Close()

		var body AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &body); err != nil {
			t.Fatalf("decode frame: %v", err)
		}
		if body.HasNewReviews {
			t.Errorf("hasNewReviews = true on initial frame; baseline == current should yield false")
		}
	})

	t.Run("StreamAppJobsSummary_hasNewReviews_trueOnTransitionWhenCountGrew", func(t *testing.T) {
		// hasNewReviews can only flip true on the emit where previousJob.id
		// transitions to a new value AND the refreshed count exceeds the
		// running baseline. Drive a job-id transition (41 → 42) and grow the
		// count across the transition.
		job41 := &reviews.IngestionJob{
			ID: 41, AppID: 7, Status: reviews.IngestionJobStatusCompleted,
			JobStartTime: time.Date(2026, 5, 17, 11, 0, 0, 0, time.UTC),
		}
		job42 := &reviews.IngestionJob{
			ID: 42, AppID: 7, Status: reviews.IngestionJobStatusCompleted,
			JobStartTime: time.Date(2026, 5, 17, 11, 30, 0, 0, time.UTC),
		}
		summaries := []*reviews.AppJobsSummary{
			{Status: reviews.JobsSummaryStatusAvailableToSchedule, PreviousJob: job41},
			{Status: reviews.JobsSummaryStatusAvailableToSchedule, PreviousJob: job42},
		}
		var calls int32
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				i := int(atomic.AddInt32(&calls, 1)) - 1
				if i >= len(summaries) {
					i = len(summaries) - 1
				}
				return summaries[i], nil
			},
			// idx 0: stream-open baseline = 10.
			// idx 1: transition 0→41 refetch = 10 (no growth → first frame false).
			// idx 2: transition 41→42 refetch = 12 (12 > 10 → second frame true).
			countByAppFn: func(_ context.Context, _ int64, idx int) (int64, error) {
				if idx <= 1 {
					return 10, nil
				}
				return 12, nil
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		h := newHandler(rsvc, asvc)
		h.jobsStreamPoll = 5 * time.Millisecond
		h.jobsStreamKeepalive = 1 * time.Hour

		srv := httptest.NewServer(newRouterForTest(h))
		defer srv.Close()

		stream := openSSE(t, srv, "/api/apps/apple-389801252/reviews/jobs")
		defer stream.Close()

		var first AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &first); err != nil {
			t.Fatalf("decode first frame: %v", err)
		}
		if first.HasNewReviews {
			t.Errorf("first.hasNewReviews = true; want false (10 == 10 on 0→41 transition)")
		}
		if first.PreviousJob == nil || first.PreviousJob.ID != 41 {
			t.Errorf("first.previousJob = %+v, want id=41", first.PreviousJob)
		}

		var second AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &second); err != nil {
			t.Fatalf("decode second frame: %v", err)
		}
		if !second.HasNewReviews {
			t.Errorf("second.hasNewReviews = false; want true (12 > 10 on 41→42 transition)")
		}
		if second.PreviousJob == nil || second.PreviousJob.ID != 42 {
			t.Errorf("second.previousJob = %+v, want id=42", second.PreviousJob)
		}
	})

	t.Run("StreamAppJobsSummary_hasNewReviews_spikesOnTransitionThenResets", func(t *testing.T) {
		// Same previousJob across two emits — the flag must spike true on
		// the transition emit and reset to false on the very next poll
		// (baseline has advanced; current is no longer ahead). This locks
		// the spike-not-sticky semantic the frontend relies on.
		completedJob := jobFixture()
		completedJob.Status = reviews.IngestionJobStatusCompleted
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				return &reviews.AppJobsSummary{
					Status:      reviews.JobsSummaryStatusAvailableToSchedule,
					PreviousJob: completedJob,
				}, nil
			},
			// idx 0 baseline = 5. idx 1 (0→42 transition) = 7. No further
			// fetches expected — previousJob.id stays at 42.
			countByAppFn: func(_ context.Context, _ int64, idx int) (int64, error) {
				if idx == 0 {
					return 5, nil
				}
				return 7, nil
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		h := newHandler(rsvc, asvc)
		h.jobsStreamPoll = 5 * time.Millisecond
		h.jobsStreamKeepalive = 1 * time.Hour

		srv := httptest.NewServer(newRouterForTest(h))
		defer srv.Close()

		stream := openSSE(t, srv, "/api/apps/apple-389801252/reviews/jobs")
		defer stream.Close()

		var first AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &first); err != nil {
			t.Fatalf("decode first frame: %v", err)
		}
		if !first.HasNewReviews {
			t.Errorf("first.hasNewReviews = false; want true (7 > 5 on transition emit)")
		}

		var second AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &second); err != nil {
			t.Fatalf("decode second frame: %v", err)
		}
		if second.HasNewReviews {
			t.Errorf("second.hasNewReviews = true; want false (no transition; baseline now == current)")
		}
	})

	t.Run("StreamAppJobsSummary_hasNewReviews_falseOnZeroAddTransition", func(t *testing.T) {
		// Regression: the user's original bug. Once the running baseline
		// has advanced past stream-open, a subsequent job.id transition
		// that adds zero reviews must NOT re-emit hasNewReviews=true.
		job41 := &reviews.IngestionJob{
			ID: 41, AppID: 7, Status: reviews.IngestionJobStatusCompleted,
			JobStartTime: time.Date(2026, 5, 17, 11, 0, 0, 0, time.UTC),
		}
		job42 := &reviews.IngestionJob{
			ID: 42, AppID: 7, Status: reviews.IngestionJobStatusCompleted,
			JobStartTime: time.Date(2026, 5, 17, 11, 30, 0, 0, time.UTC),
		}
		summaries := []*reviews.AppJobsSummary{
			{Status: reviews.JobsSummaryStatusAvailableToSchedule},                       // no previous job yet
			{Status: reviews.JobsSummaryStatusAvailableToSchedule, PreviousJob: job41},   // job 1 done, +5 reviews
			{Status: reviews.JobsSummaryStatusAvailableToSchedule, PreviousJob: job42},   // job 2 done, +0 reviews
		}
		var calls int32
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				i := int(atomic.AddInt32(&calls, 1)) - 1
				if i >= len(summaries) {
					i = len(summaries) - 1
				}
				return summaries[i], nil
			},
			// idx 0 baseline = 0. idx 1 (0→41 transition) = 5. idx 2 (41→42
			// transition) = 5 (job 42 found no new reviews).
			countByAppFn: func(_ context.Context, _ int64, idx int) (int64, error) {
				if idx == 0 {
					return 0, nil
				}
				return 5, nil
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		h := newHandler(rsvc, asvc)
		h.jobsStreamPoll = 5 * time.Millisecond
		h.jobsStreamKeepalive = 1 * time.Hour

		srv := httptest.NewServer(newRouterForTest(h))
		defer srv.Close()

		stream := openSSE(t, srv, "/api/apps/apple-389801252/reviews/jobs")
		defer stream.Close()

		var first AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &first); err != nil {
			t.Fatalf("decode first frame: %v", err)
		}
		if first.HasNewReviews || first.PreviousJob != nil {
			t.Errorf("first frame: hasNew=%t, previousJob=%+v; want false, nil", first.HasNewReviews, first.PreviousJob)
		}

		var second AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &second); err != nil {
			t.Fatalf("decode second frame: %v", err)
		}
		if !second.HasNewReviews {
			t.Errorf("second frame (0→41, +5 reviews): hasNew=false; want true")
		}
		if second.PreviousJob == nil || second.PreviousJob.ID != 41 {
			t.Errorf("second.previousJob = %+v, want id=41", second.PreviousJob)
		}

		var third AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &third); err != nil {
			t.Fatalf("decode third frame: %v", err)
		}
		if third.HasNewReviews {
			t.Errorf("third frame (41→42, +0 reviews): hasNew=true; want false — this is the regression")
		}
		if third.PreviousJob == nil || third.PreviousJob.ID != 42 {
			t.Errorf("third.previousJob = %+v, want id=42", third.PreviousJob)
		}
	})

	t.Run("StreamAppJobsSummary_hasNewReviews_falseWhenPreviousFailed", func(t *testing.T) {
		failedJob := jobFixture()
		failedJob.Status = reviews.IngestionJobStatusFailed
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				return &reviews.AppJobsSummary{
					Status:      reviews.JobsSummaryStatusError,
					PreviousJob: failedJob,
				}, nil
			},
			countByAppFn: func(_ context.Context, _ int64, idx int) (int64, error) {
				if idx == 0 {
					return 5, nil // baseline
				}
				return 20, nil // current — grew past baseline
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		srv := httptest.NewServer(newRouterForTest(newHandler(rsvc, asvc)))
		defer srv.Close()

		stream := openSSE(t, srv, "/api/apps/apple-389801252/reviews/jobs")
		defer stream.Close()

		var body AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &body); err != nil {
			t.Fatalf("decode frame: %v", err)
		}
		if body.HasNewReviews {
			t.Errorf("hasNewReviews = true with previous job failed; want false")
		}
	})

	t.Run("StreamAppJobsSummary_hasNewReviews_falseWhenPreviousNil", func(t *testing.T) {
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				return &reviews.AppJobsSummary{Status: reviews.JobsSummaryStatusAvailableToSchedule}, nil
			},
			countByAppFn: func(_ context.Context, _ int64, idx int) (int64, error) {
				if idx == 0 {
					return 0, nil
				}
				return 100, nil
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		srv := httptest.NewServer(newRouterForTest(newHandler(rsvc, asvc)))
		defer srv.Close()

		stream := openSSE(t, srv, "/api/apps/apple-389801252/reviews/jobs")
		defer stream.Close()

		var body AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &body); err != nil {
			t.Fatalf("decode frame: %v", err)
		}
		if body.HasNewReviews {
			t.Errorf("hasNewReviews = true with no previous job; want false")
		}
	})

	t.Run("StreamAppJobsSummary_hasNewReviews_falseWhenCountErrors", func(t *testing.T) {
		completedJob := jobFixture()
		completedJob.Status = reviews.IngestionJobStatusCompleted
		rsvc := &fakeReviewsService{
			getSummaryFn: func(context.Context, int64) (*reviews.AppJobsSummary, error) {
				return &reviews.AppJobsSummary{
					Status:      reviews.JobsSummaryStatusAvailableToSchedule,
					PreviousJob: completedJob,
				}, nil
			},
			// Baseline succeeds; the emit-time count errors → handler treats
			// current as equal to baseline so hasNewReviews stays false.
			countByAppFn: func(_ context.Context, _ int64, idx int) (int64, error) {
				if idx == 0 {
					return 10, nil
				}
				return 0, errors.New("count blew up")
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		srv := httptest.NewServer(newRouterForTest(newHandler(rsvc, asvc)))
		defer srv.Close()

		stream := openSSE(t, srv, "/api/apps/apple-389801252/reviews/jobs")
		defer stream.Close()

		var body AppJobsSummaryResponse
		if err := json.Unmarshal([]byte(stream.next(t)), &body); err != nil {
			t.Fatalf("decode frame: %v", err)
		}
		if body.HasNewReviews {
			t.Errorf("hasNewReviews = true when count fetch errored; want false")
		}
	})

	t.Run("ListReviews_defaults_limit20_offset0_range48h", func(t *testing.T) {
		rsvc := &fakeReviewsService{}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/apple-389801252/reviews", nil)

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
		}
		if rsvc.listCall.count != 20 || rsvc.listCall.offset != 0 {
			t.Errorf("service called with (count=%d, offset=%d), want (20, 0)", rsvc.listCall.count, rsvc.listCall.offset)
		}
		if rsvc.listCall.rng != reviews.Range48H {
			t.Errorf("range = %q, want 48h", rsvc.listCall.rng)
		}
	})

	t.Run("ListReviews_explicit_limit5_offset10", func(t *testing.T) {
		rsvc := &fakeReviewsService{}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/apple-389801252/reviews?limit=5&offset=10", nil)

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
		if rsvc.listCall.count != 5 || rsvc.listCall.offset != 10 {
			t.Errorf("service called with (count=%d, offset=%d), want (5, 10)", rsvc.listCall.count, rsvc.listCall.offset)
		}
	})

	t.Run("ListReviews_clampsLimitTo100", func(t *testing.T) {
		rsvc := &fakeReviewsService{}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/apple-389801252/reviews?limit=500", nil)

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
		if rsvc.listCall.count != 100 {
			t.Errorf("count = %d, want 100", rsvc.listCall.count)
		}
	})

	t.Run("ListReviews_rejectsZeroLimit", func(t *testing.T) {
		rsvc := &fakeReviewsService{}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/apple-389801252/reviews?limit=0", nil)

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("ListReviews_rejectsNegativeLimit", func(t *testing.T) {
		rsvc := &fakeReviewsService{}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/apple-389801252/reviews?limit=-1", nil)

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("ListReviews_rejectsNonIntegerLimit", func(t *testing.T) {
		rsvc := &fakeReviewsService{}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/apple-389801252/reviews?limit=abc", nil)

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("ListReviews_rejectsNegativeOffset", func(t *testing.T) {
		rsvc := &fakeReviewsService{}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/apple-389801252/reviews?offset=-1", nil)

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("ListReviews_appNotFound_returns404", func(t *testing.T) {
		rsvc := &fakeReviewsService{}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return nil, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/missing/reviews", nil)

		if rr.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rr.Code)
		}
	})

	t.Run("ListReviews_invalidRange_returns400", func(t *testing.T) {
		rsvc := &fakeReviewsService{
			getRecentFn: func(context.Context, int64, int, int, reviews.RecentRange) ([]reviews.Review, error) {
				return nil, reviews.ErrInvalidRange
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/apple-389801252/reviews?range=99h", nil)

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("ListReviews_happy_returnsWrappedArray", func(t *testing.T) {
		now := time.Date(2026, 5, 17, 12, 0, 0, 0, time.UTC)
		want := []reviews.Review{
			{ID: 1, ExternalID: "ext-1", AppID: 7, Author: "Alice", Score: 5, Title: "Nice", Body: "Loved it", ReviewedAt: now, CreatedAt: now},
			{ID: 2, ExternalID: "ext-2", AppID: 7, Author: "Bob", Score: 3, ReviewedAt: now, CreatedAt: now},
		}
		rsvc := &fakeReviewsService{
			getRecentFn: func(context.Context, int64, int, int, reviews.RecentRange) ([]reviews.Review, error) {
				return want, nil
			},
		}
		asvc := &fakeAppsService{
			getBySlugFn: func(context.Context, string) (*apps.App, error) { return app, nil },
		}
		rr := do(t, newRouterForTest(newHandler(rsvc, asvc)), http.MethodGet, "/api/apps/apple-389801252/reviews", nil)

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
		}
		var body ListReviewsResponse
		decodeBody(t, rr, &body)
		if len(body.Reviews) != 2 {
			t.Fatalf("len(reviews) = %d, want 2", len(body.Reviews))
		}
		if body.Reviews[0].ExternalID != "ext-1" {
			t.Errorf("reviews[0].externalId = %q, want ext-1", body.Reviews[0].ExternalID)
		}
	})
}
