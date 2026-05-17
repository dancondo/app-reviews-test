package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"runway/backend/internal/modules/apps"
	"runway/backend/internal/shared/providers/itunes"
)

type fakeReviewsRepository struct {
	getFn                     func(ctx context.Context, appID int64, count, offset int, from, until time.Time) ([]Review, error)
	getMostRecentExternalIDFn func(ctx context.Context, appID int64) (string, error)
	countByAppFn              func(ctx context.Context, appID int64) (int64, error)
	createFn                  func(ctx context.Context, in CreateReviewInput) (*Review, error)
}

func (f *fakeReviewsRepository) GetAppReviewsByDateRange(
	ctx context.Context, appID int64, count, offset int, from, until time.Time,
) ([]Review, error) {
	return f.getFn(ctx, appID, count, offset, from, until)
}

func (f *fakeReviewsRepository) GetMostRecentReviewExternalIDByAppID(
	ctx context.Context, appID int64,
) (string, error) {
	if f.getMostRecentExternalIDFn == nil {
		return "", nil
	}
	return f.getMostRecentExternalIDFn(ctx, appID)
}

func (f *fakeReviewsRepository) CountReviewsByAppID(
	ctx context.Context, appID int64,
) (int64, error) {
	if f.countByAppFn == nil {
		return 0, nil
	}
	return f.countByAppFn(ctx, appID)
}

func (f *fakeReviewsRepository) CreateReview(
	ctx context.Context, in CreateReviewInput,
) (*Review, error) {
	return f.createFn(ctx, in)
}

type fakeItunesClient struct {
	getFn func(ctx context.Context, p itunes.GetReviewsParams) (*itunes.ReviewFeed, error)
}

func (f *fakeItunesClient) GetReviews(ctx context.Context, p itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
	return f.getFn(ctx, p)
}

type fakeJobsRepo struct {
	createJobFn             func(ctx context.Context, appID int64, mode IngestionJobMode, startAt time.Time, lastExtID string) (*IngestionJob, error)
	getJobByIDFn            func(ctx context.Context, id int64) (*IngestionJob, error)
	getActiveByAppIDFn      func(ctx context.Context, appID int64) (*IngestionJob, error)
	getMostRecentInactiveFn func(ctx context.Context, appID int64) (*IngestionJob, error)
	hasCompletedJobFn       func(ctx context.Context, appID int64) (bool, error)
	claimNextQueuedJobFn    func(ctx context.Context) (*IngestionJob, error)
	reclaimOrphanedFn       func(ctx context.Context) ([]int64, error)
	applyPageResultFn       func(ctx context.Context, jobID int64, page int, lastExtID string, inputs []CreateReviewInput) ([]Review, error)
	markJobCompletedFn      func(ctx context.Context, id int64) error
	markJobFailedFn         func(ctx context.Context, id int64, errMsg string) error
}

func (f *fakeJobsRepo) CreateJob(ctx context.Context, appID int64, mode IngestionJobMode, startAt time.Time, lastExtID string) (*IngestionJob, error) {
	return f.createJobFn(ctx, appID, mode, startAt, lastExtID)
}
func (f *fakeJobsRepo) GetJobByID(ctx context.Context, id int64) (*IngestionJob, error) {
	return f.getJobByIDFn(ctx, id)
}
func (f *fakeJobsRepo) GetActiveJobByAppID(ctx context.Context, appID int64) (*IngestionJob, error) {
	return f.getActiveByAppIDFn(ctx, appID)
}
func (f *fakeJobsRepo) GetMostRecentInactiveJobByAppID(ctx context.Context, appID int64) (*IngestionJob, error) {
	if f.getMostRecentInactiveFn == nil {
		return nil, nil
	}
	return f.getMostRecentInactiveFn(ctx, appID)
}
func (f *fakeJobsRepo) HasCompletedJob(ctx context.Context, appID int64) (bool, error) {
	return f.hasCompletedJobFn(ctx, appID)
}
func (f *fakeJobsRepo) ClaimNextQueuedJob(ctx context.Context) (*IngestionJob, error) {
	if f.claimNextQueuedJobFn == nil {
		return nil, nil
	}
	return f.claimNextQueuedJobFn(ctx)
}
func (f *fakeJobsRepo) ReclaimOrphanedJobs(ctx context.Context) ([]int64, error) {
	if f.reclaimOrphanedFn == nil {
		return nil, nil
	}
	return f.reclaimOrphanedFn(ctx)
}
func (f *fakeJobsRepo) ApplyPageResult(ctx context.Context, jobID int64, page int, lastExtID string, inputs []CreateReviewInput) ([]Review, error) {
	return f.applyPageResultFn(ctx, jobID, page, lastExtID, inputs)
}
func (f *fakeJobsRepo) MarkJobCompleted(ctx context.Context, id int64) error {
	if f.markJobCompletedFn == nil {
		return nil
	}
	return f.markJobCompletedFn(ctx, id)
}
func (f *fakeJobsRepo) MarkJobFailed(ctx context.Context, id int64, errMsg string) error {
	if f.markJobFailedFn == nil {
		return nil
	}
	return f.markJobFailedFn(ctx, id, errMsg)
}

type fakeAppsService struct {
	getByIDFn func(ctx context.Context, id int64) (*apps.App, error)
}

func (f *fakeAppsService) GetAllApps(context.Context, int, int) ([]apps.App, error) {
	return nil, nil
}
func (f *fakeAppsService) GetAppByID(ctx context.Context, id int64) (*apps.App, error) {
	if f.getByIDFn == nil {
		return nil, nil
	}
	return f.getByIDFn(ctx, id)
}
func (f *fakeAppsService) GetAppByExternalID(context.Context, apps.Provider, string) (*apps.App, error) {
	return nil, nil
}
func (f *fakeAppsService) GetAppBySlug(context.Context, string) (*apps.App, error) {
	return nil, nil
}
func (f *fakeAppsService) CreateApp(context.Context, string, string, apps.Provider) (*apps.App, error) {
	return nil, nil
}

func newTestService(t *testing.T, fake *fakeReviewsRepository, fixedNow time.Time) *reviewsService {
	t.Helper()
	return &reviewsService{
		repository: fake,
		now:        func() time.Time { return fixedNow },
	}
}

func newTestServiceWithClient(t *testing.T, fake *fakeReviewsRepository, client itunes.Client, fixedNow time.Time) *reviewsService {
	t.Helper()
	return &reviewsService{
		repository:   fake,
		itunesClient: client,
		now:          func() time.Time { return fixedNow },
	}
}

func newTestServiceWithJobs(t *testing.T, jobs IngestionJobsRepository, client itunes.Client, fixedNow time.Time) *reviewsService {
	t.Helper()
	return &reviewsService{
		repository:   &fakeReviewsRepository{},
		itunesClient: client,
		jobs:         jobs,
		now:          func() time.Time { return fixedNow },
	}
}

func newTestServiceWithJobsAndReviews(t *testing.T, jobs IngestionJobsRepository, repo ReviewsRepository, fixedNow time.Time) *reviewsService {
	t.Helper()
	return &reviewsService{
		repository: repo,
		jobs:       jobs,
		now:        func() time.Time { return fixedNow },
	}
}

func newTestServiceWithJobsAndApps(
	t *testing.T,
	jobs IngestionJobsRepository,
	appsSvc apps.AppsService,
	client itunes.Client,
	fixedNow time.Time,
) *reviewsService {
	t.Helper()
	return &reviewsService{
		repository:   &fakeReviewsRepository{},
		itunesClient: client,
		jobs:         jobs,
		apps:         appsSvc,
		now:          func() time.Time { return fixedNow },
	}
}

func intPtr(n int) *int { return &n }

func TestReviewsService(t *testing.T) {
	ctx := context.Background()
	fixedNow := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)

	t.Run("GetRecentReviewsByAppID_tableDriven", func(t *testing.T) {
		cases := []struct {
			rng      RecentRange
			expected time.Duration
		}{
			{Range1H, 1 * time.Hour},
			{Range12H, 12 * time.Hour},
			{Range24H, 24 * time.Hour},
			{Range48H, 48 * time.Hour},
			{Range1W, 7 * 24 * time.Hour},
			{Range1M, 30 * 24 * time.Hour},
		}

		for _, tc := range cases {
			tc := tc
			t.Run(string(tc.rng), func(t *testing.T) {
				var (
					gotAppID  int64
					gotCount  int
					gotOffset int
					gotFrom   time.Time
					gotUntil  time.Time
				)
				fake := &fakeReviewsRepository{
					getFn: func(_ context.Context, appID int64, count, offset int, from, until time.Time) ([]Review, error) {
						gotAppID = appID
						gotCount = count
						gotOffset = offset
						gotFrom = from
						gotUntil = until
						return []Review{{ID: 1}}, nil
					},
				}
				svc := newTestService(t, fake, fixedNow)

				got, err := svc.GetRecentReviewsByAppID(ctx, 42, 25, 5, tc.rng)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if len(got) != 1 || got[0].ID != 1 {
					t.Errorf("got %+v, want one row with ID=1", got)
				}
				if gotAppID != 42 {
					t.Errorf("appID = %d, want 42", gotAppID)
				}
				if gotCount != 25 {
					t.Errorf("count = %d, want 25", gotCount)
				}
				if gotOffset != 5 {
					t.Errorf("offset = %d, want 5", gotOffset)
				}
				if !gotUntil.Equal(fixedNow) {
					t.Errorf("until = %v, want %v", gotUntil, fixedNow)
				}
				wantFrom := fixedNow.Add(-tc.expected)
				if !gotFrom.Equal(wantFrom) {
					t.Errorf("from = %v, want %v", gotFrom, wantFrom)
				}
			})
		}
	})

	t.Run("GetRecentReviewsByAppID_invalidRange", func(t *testing.T) {
		fake := &fakeReviewsRepository{}
		svc := newTestService(t, fake, fixedNow)

		got, err := svc.GetRecentReviewsByAppID(ctx, 42, 25, 0, RecentRange("90d"))
		if !errors.Is(err, ErrInvalidRange) {
			t.Errorf("err = %v, want ErrInvalidRange", err)
		}
		if got != nil {
			t.Errorf("got = %v, want nil on invalid range", got)
		}
	})

	t.Run("GetRecentReviewsByAppID_repoError", func(t *testing.T) {
		boom := errors.New("db down")
		fake := &fakeReviewsRepository{
			getFn: func(context.Context, int64, int, int, time.Time, time.Time) ([]Review, error) {
				return nil, boom
			},
		}
		svc := newTestService(t, fake, fixedNow)

		_, err := svc.GetRecentReviewsByAppID(ctx, 1, 10, 0, Range1H)
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
	})

	t.Run("CreateReview_passthrough", func(t *testing.T) {
		in := CreateReviewInput{
			AppID:      7,
			Score:      5,
			ExternalID: "ext-1",
			Author:     "Alice",
			ReviewedAt: fixedNow,
		}
		want := &Review{ID: 100, ExternalID: "ext-1", AppID: 7}

		var gotIn CreateReviewInput
		fake := &fakeReviewsRepository{
			createFn: func(_ context.Context, got CreateReviewInput) (*Review, error) {
				gotIn = got
				return want, nil
			},
		}
		svc := newTestService(t, fake, fixedNow)

		got, err := svc.CreateReview(ctx, in)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != want {
			t.Errorf("got = %+v, want %+v", got, want)
		}
		if gotIn != in {
			t.Errorf("input passed to repo = %+v, want %+v", gotIn, in)
		}
	})

	t.Run("CreateReview_duplicate", func(t *testing.T) {
		fake := &fakeReviewsRepository{
			createFn: func(context.Context, CreateReviewInput) (*Review, error) {
				return nil, ErrDuplicateReview
			},
		}
		svc := newTestService(t, fake, fixedNow)

		_, err := svc.CreateReview(ctx, CreateReviewInput{})
		if !errors.Is(err, ErrDuplicateReview) {
			t.Errorf("err = %v, want ErrDuplicateReview", err)
		}
	})

	t.Run("FetchReviewsFromProvider_googleNotImplemented", func(t *testing.T) {
		called := false
		client := &fakeItunesClient{
			getFn: func(context.Context, itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				called = true
				return nil, nil
			},
		}
		svc := newTestServiceWithClient(t, &fakeReviewsRepository{}, client, fixedNow)

		got, next, prev, err := svc.FetchReviewsFromProvider(ctx, apps.ProviderGoogle, "ext-1", 1)
		if !errors.Is(err, ErrProviderNotImplemented) {
			t.Errorf("err = %v, want ErrProviderNotImplemented", err)
		}
		if got != nil || next != 0 || prev != 0 {
			t.Errorf("got = %+v / next=%d / prev=%d, want all zero", got, next, prev)
		}
		if called {
			t.Errorf("itunes client should not have been called")
		}
	})

	t.Run("FetchReviewsFromProvider_invalidProvider", func(t *testing.T) {
		called := false
		client := &fakeItunesClient{
			getFn: func(context.Context, itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				called = true
				return nil, nil
			},
		}
		svc := newTestServiceWithClient(t, &fakeReviewsRepository{}, client, fixedNow)

		_, _, _, err := svc.FetchReviewsFromProvider(ctx, apps.Provider("amazon"), "ext-1", 1)
		if !errors.Is(err, ErrProviderNotImplemented) {
			t.Errorf("err = %v, want ErrProviderNotImplemented", err)
		}
		if called {
			t.Errorf("itunes client should not have been called")
		}
	})

	t.Run("FetchReviewsFromProvider_apple_normalizes", func(t *testing.T) {
		updated := time.Date(2026, 5, 15, 10, 30, 0, 0, time.UTC)
		raw := itunes.RawReview{
			ID:      itunes.Labeled{Label: "rev-42"},
			Author:  itunes.ReviewAuthor{Name: itunes.Labeled{Label: "Alice"}},
			Rating:  itunes.Labeled{Label: "5"},
			Title:   itunes.Labeled{Label: "Great app"},
			Content: itunes.Labeled{Label: "Love it"},
			Version: itunes.Labeled{Label: "1.2.3"},
			Updated: itunes.Labeled{Label: updated.Format(time.RFC3339)},
		}
		var gotParams itunes.GetReviewsParams
		client := &fakeItunesClient{
			getFn: func(_ context.Context, p itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				gotParams = p
				return &itunes.ReviewFeed{
					AppID:   p.AppID,
					Page:    p.Page,
					Reviews: []itunes.RawReview{raw},
				}, nil
			},
		}
		svc := newTestServiceWithClient(t, &fakeReviewsRepository{}, client, fixedNow)

		got, next, prev, err := svc.FetchReviewsFromProvider(ctx, apps.ProviderApple, "389801252", 2)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotParams.AppID != "389801252" || gotParams.Page != 2 || gotParams.SortBy != itunes.ReviewSortByMostRecent {
			t.Errorf("client params = %+v, want AppID=389801252, Page=2, SortBy=mostRecent", gotParams)
		}
		if len(got) != 1 {
			t.Fatalf("got %d reviews, want 1", len(got))
		}
		rv := got[0]
		if rv.ExternalID != "rev-42" || rv.Author != "Alice" || rv.Score != 5 ||
			rv.Title != "Great app" || rv.Body != "Love it" || rv.Version != "1.2.3" {
			t.Errorf("normalized review = %+v, fields wrong", rv)
		}
		if !rv.ReviewedAt.Equal(updated) {
			t.Errorf("ReviewedAt = %v, want %v", rv.ReviewedAt, updated)
		}
		var roundTrip itunes.RawReview
		if err := json.Unmarshal([]byte(rv.RawPayload), &roundTrip); err != nil {
			t.Fatalf("RawPayload should round-trip as RawReview: %v (payload=%q)", err, rv.RawPayload)
		}
		if roundTrip != raw {
			t.Errorf("RawPayload round-trip = %+v, want %+v", roundTrip, raw)
		}
		if rv.ID != 0 || rv.AppID != 0 || !rv.CreatedAt.IsZero() {
			t.Errorf("DB-assigned fields should be zero, got ID=%d AppID=%d CreatedAt=%v", rv.ID, rv.AppID, rv.CreatedAt)
		}
		if next != 0 || prev != 0 {
			t.Errorf("pagination should be 0 when feed omits links, got next=%d prev=%d", next, prev)
		}
	})

	t.Run("FetchReviewsFromProvider_apple_paginationPlumbed", func(t *testing.T) {
		client := &fakeItunesClient{
			getFn: func(context.Context, itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				return &itunes.ReviewFeed{
					NextPage:     intPtr(3),
					PreviousPage: intPtr(1),
				}, nil
			},
		}
		svc := newTestServiceWithClient(t, &fakeReviewsRepository{}, client, fixedNow)

		got, next, prev, err := svc.FetchReviewsFromProvider(ctx, apps.ProviderApple, "ext", 2)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("got %d reviews, want 0", len(got))
		}
		if next != 3 || prev != 1 {
			t.Errorf("next=%d prev=%d, want next=3 prev=1", next, prev)
		}
	})

	t.Run("FetchReviewsFromProvider_apple_clientError", func(t *testing.T) {
		httpErr := &itunes.HTTPError{Status: 404, Body: "not found"}
		client := &fakeItunesClient{
			getFn: func(context.Context, itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				return nil, httpErr
			},
		}
		svc := newTestServiceWithClient(t, &fakeReviewsRepository{}, client, fixedNow)

		_, _, _, err := svc.FetchReviewsFromProvider(ctx, apps.ProviderApple, "ext", 1)
		var asHTTP *itunes.HTTPError
		if !errors.As(err, &asHTTP) {
			t.Fatalf("err = %v, want unwrappable to *itunes.HTTPError", err)
		}
		if asHTTP.Status != 404 {
			t.Errorf("status = %d, want 404", asHTTP.Status)
		}
		if !strings.Contains(err.Error(), "reviews: fetch") {
			t.Errorf("err message should be scoped to reviews: fetch, got %q", err.Error())
		}
	})

	t.Run("FetchReviewsFromProvider_apple_badRating", func(t *testing.T) {
		client := &fakeItunesClient{
			getFn: func(context.Context, itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				return &itunes.ReviewFeed{Reviews: []itunes.RawReview{{
					Rating:  itunes.Labeled{Label: "five"},
					Updated: itunes.Labeled{Label: time.Now().UTC().Format(time.RFC3339)},
				}}}, nil
			},
		}
		svc := newTestServiceWithClient(t, &fakeReviewsRepository{}, client, fixedNow)

		_, _, _, err := svc.FetchReviewsFromProvider(ctx, apps.ProviderApple, "ext", 1)
		if err == nil || !strings.Contains(err.Error(), "parse rating") {
			t.Errorf("err = %v, want parse rating error", err)
		}
	})

	t.Run("FetchReviewsFromProvider_apple_badTimestamp", func(t *testing.T) {
		client := &fakeItunesClient{
			getFn: func(context.Context, itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				return &itunes.ReviewFeed{Reviews: []itunes.RawReview{{
					Rating:  itunes.Labeled{Label: "4"},
					Updated: itunes.Labeled{Label: "not-a-time"},
				}}}, nil
			},
		}
		svc := newTestServiceWithClient(t, &fakeReviewsRepository{}, client, fixedNow)

		_, _, _, err := svc.FetchReviewsFromProvider(ctx, apps.ProviderApple, "ext", 1)
		if err == nil || !strings.Contains(err.Error(), "parse updated") {
			t.Errorf("err = %v, want parse updated error", err)
		}
	})

	t.Run("EnqueueScan_firstTime_picksFullScan", func(t *testing.T) {
		startAt := fixedNow.Add(15 * time.Minute)
		var gotMode IngestionJobMode
		var gotStartAt time.Time
		var gotWatermark string
		want := &IngestionJob{ID: 42, AppID: 7, Mode: IngestionJobModeFullScan, JobStartTime: startAt}
		jobs := &fakeJobsRepo{
			hasCompletedJobFn: func(context.Context, int64) (bool, error) { return false, nil },
			createJobFn: func(_ context.Context, appID int64, mode IngestionJobMode, startAt time.Time, lastExtID string) (*IngestionJob, error) {
				gotMode = mode
				gotStartAt = startAt
				gotWatermark = lastExtID
				return want, nil
			},
		}
		reviewsRepo := &fakeReviewsRepository{
			getMostRecentExternalIDFn: func(context.Context, int64) (string, error) {
				t.Fatal("GetMostRecentReviewExternalIDByAppID should not be called when hasCompleted=false")
				return "", nil
			},
		}
		svc := newTestServiceWithJobsAndReviews(t, jobs, reviewsRepo, fixedNow)

		got, already, err := svc.EnqueueScan(ctx, 7, startAt)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotMode != IngestionJobModeFullScan {
			t.Errorf("createJob mode = %q, want full_scan", gotMode)
		}
		if !gotStartAt.Equal(startAt) {
			t.Errorf("createJob startAt = %v, want %v", gotStartAt, startAt)
		}
		if gotWatermark != "" {
			t.Errorf("createJob watermark = %q, want empty", gotWatermark)
		}
		if got != want || already {
			t.Errorf("got=(%+v, %t), want=(%+v, false)", got, already, want)
		}
	})

	t.Run("EnqueueScan_subsequent_picksMostRecent_seedsWatermark", func(t *testing.T) {
		startAt := fixedNow
		var gotMode IngestionJobMode
		var gotWatermark string
		want := &IngestionJob{ID: 43, AppID: 7, Mode: IngestionJobModeMostRecent, JobStartTime: startAt, LastProcessedReviewExternalID: "ext-99"}
		jobs := &fakeJobsRepo{
			hasCompletedJobFn: func(context.Context, int64) (bool, error) { return true, nil },
			createJobFn: func(_ context.Context, appID int64, mode IngestionJobMode, _ time.Time, lastExtID string) (*IngestionJob, error) {
				gotMode = mode
				gotWatermark = lastExtID
				return want, nil
			},
		}
		reviewsRepo := &fakeReviewsRepository{
			getMostRecentExternalIDFn: func(_ context.Context, appID int64) (string, error) {
				if appID != 7 {
					t.Errorf("GetMostRecentReviewExternalIDByAppID appID = %d, want 7", appID)
				}
				return "ext-99", nil
			},
		}
		svc := newTestServiceWithJobsAndReviews(t, jobs, reviewsRepo, fixedNow)

		got, already, err := svc.EnqueueScan(ctx, 7, startAt)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotMode != IngestionJobModeMostRecent {
			t.Errorf("createJob mode = %q, want most_recent", gotMode)
		}
		if gotWatermark != "ext-99" {
			t.Errorf("createJob watermark = %q, want %q", gotWatermark, "ext-99")
		}
		if got != want || already {
			t.Errorf("got=(%+v, %t), want=(%+v, false)", got, already, want)
		}
	})

	t.Run("EnqueueScan_subsequent_noReviewsStored_passesEmptyWatermark", func(t *testing.T) {
		startAt := fixedNow
		var gotMode IngestionJobMode
		var gotWatermark string
		want := &IngestionJob{ID: 44, AppID: 7, Mode: IngestionJobModeMostRecent, JobStartTime: startAt}
		jobs := &fakeJobsRepo{
			hasCompletedJobFn: func(context.Context, int64) (bool, error) { return true, nil },
			createJobFn: func(_ context.Context, appID int64, mode IngestionJobMode, _ time.Time, lastExtID string) (*IngestionJob, error) {
				gotMode = mode
				gotWatermark = lastExtID
				return want, nil
			},
		}
		reviewsRepo := &fakeReviewsRepository{
			getMostRecentExternalIDFn: func(context.Context, int64) (string, error) { return "", nil },
		}
		svc := newTestServiceWithJobsAndReviews(t, jobs, reviewsRepo, fixedNow)

		_, _, err := svc.EnqueueScan(ctx, 7, startAt)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotMode != IngestionJobModeMostRecent {
			t.Errorf("createJob mode = %q, want most_recent", gotMode)
		}
		if gotWatermark != "" {
			t.Errorf("createJob watermark = %q, want empty", gotWatermark)
		}
	})

	t.Run("EnqueueScan_subsequent_lookupError_wraps", func(t *testing.T) {
		boom := errors.New("db down")
		jobs := &fakeJobsRepo{
			hasCompletedJobFn: func(context.Context, int64) (bool, error) { return true, nil },
			createJobFn: func(context.Context, int64, IngestionJobMode, time.Time, string) (*IngestionJob, error) {
				t.Fatal("CreateJob should not be called when GetMostRecentReviewExternalIDByAppID fails")
				return nil, nil
			},
		}
		reviewsRepo := &fakeReviewsRepository{
			getMostRecentExternalIDFn: func(context.Context, int64) (string, error) { return "", boom },
		}
		svc := newTestServiceWithJobsAndReviews(t, jobs, reviewsRepo, fixedNow)

		_, _, err := svc.EnqueueScan(ctx, 7, fixedNow)
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "reviews: enqueue scan") {
			t.Errorf("err message %q missing 'reviews: enqueue scan'", err.Error())
		}
	})

	t.Run("EnqueueScan_activeExists_returnsExistingNoOp", func(t *testing.T) {
		existing := &IngestionJob{ID: 99, AppID: 7, Status: IngestionJobStatusProcessing}
		jobs := &fakeJobsRepo{
			hasCompletedJobFn: func(context.Context, int64) (bool, error) { return true, nil },
			createJobFn: func(context.Context, int64, IngestionJobMode, time.Time, string) (*IngestionJob, error) {
				return nil, ErrActiveJobExists
			},
			getActiveByAppIDFn: func(context.Context, int64) (*IngestionJob, error) {
				return existing, nil
			},
		}
		svc := newTestServiceWithJobs(t, jobs, nil, fixedNow)

		got, already, err := svc.EnqueueScan(ctx, 7, fixedNow)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != existing || !already {
			t.Errorf("got=(%+v, %t), want=(%+v, true)", got, already, existing)
		}
	})

	t.Run("EnqueueScan_activeExists_butVanishedRace_returnsSentinel", func(t *testing.T) {
		jobs := &fakeJobsRepo{
			hasCompletedJobFn: func(context.Context, int64) (bool, error) { return false, nil },
			createJobFn: func(context.Context, int64, IngestionJobMode, time.Time, string) (*IngestionJob, error) {
				return nil, ErrActiveJobExists
			},
			getActiveByAppIDFn: func(context.Context, int64) (*IngestionJob, error) {
				return nil, nil
			},
		}
		svc := newTestServiceWithJobs(t, jobs, nil, fixedNow)

		got, already, err := svc.EnqueueScan(ctx, 7, fixedNow)
		if !errors.Is(err, ErrActiveJobExists) {
			t.Errorf("err = %v, want ErrActiveJobExists", err)
		}
		if got != nil || !already {
			t.Errorf("got=(%+v, %t), want=(nil, true)", got, already)
		}
	})

	t.Run("EnqueueScan_repoError_wraps", func(t *testing.T) {
		boom := errors.New("db down")
		jobs := &fakeJobsRepo{
			hasCompletedJobFn: func(context.Context, int64) (bool, error) { return false, boom },
		}
		svc := newTestServiceWithJobs(t, jobs, nil, fixedNow)

		_, _, err := svc.EnqueueScan(ctx, 7, fixedNow)
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "reviews: enqueue scan") {
			t.Errorf("err message %q missing 'reviews: enqueue scan'", err.Error())
		}
	})

	t.Run("GetAppJobsSummary_noJobs_availableToSchedule", func(t *testing.T) {
		jobs := &fakeJobsRepo{
			getActiveByAppIDFn:      func(context.Context, int64) (*IngestionJob, error) { return nil, nil },
			getMostRecentInactiveFn: func(context.Context, int64) (*IngestionJob, error) { return nil, nil },
		}
		svc := newTestServiceWithJobs(t, jobs, nil, fixedNow)

		got, err := svc.GetAppJobsSummary(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Status != JobsSummaryStatusAvailableToSchedule {
			t.Errorf("status = %q, want available-to-schedule", got.Status)
		}
		if got.CurrentJob != nil || got.PreviousJob != nil {
			t.Errorf("expected both jobs nil, got current=%+v previous=%+v", got.CurrentJob, got.PreviousJob)
		}
	})

	t.Run("GetAppJobsSummary_queued_jobScheduled", func(t *testing.T) {
		current := &IngestionJob{ID: 1, Status: IngestionJobStatusQueued}
		jobs := &fakeJobsRepo{
			getActiveByAppIDFn:      func(context.Context, int64) (*IngestionJob, error) { return current, nil },
			getMostRecentInactiveFn: func(context.Context, int64) (*IngestionJob, error) { return nil, nil },
		}
		svc := newTestServiceWithJobs(t, jobs, nil, fixedNow)

		got, err := svc.GetAppJobsSummary(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Status != JobsSummaryStatusJobScheduled {
			t.Errorf("status = %q, want job-scheduled", got.Status)
		}
		if got.CurrentJob != current {
			t.Errorf("currentJob = %+v, want %+v", got.CurrentJob, current)
		}
	})

	t.Run("GetAppJobsSummary_processing_processing", func(t *testing.T) {
		current := &IngestionJob{ID: 1, Status: IngestionJobStatusProcessing}
		jobs := &fakeJobsRepo{
			getActiveByAppIDFn:      func(context.Context, int64) (*IngestionJob, error) { return current, nil },
			getMostRecentInactiveFn: func(context.Context, int64) (*IngestionJob, error) { return nil, nil },
		}
		svc := newTestServiceWithJobs(t, jobs, nil, fixedNow)

		got, err := svc.GetAppJobsSummary(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Status != JobsSummaryStatusProcessing {
			t.Errorf("status = %q, want processing", got.Status)
		}
	})

	t.Run("GetAppJobsSummary_lastFailed_noCurrent_error", func(t *testing.T) {
		previous := &IngestionJob{ID: 99, Status: IngestionJobStatusFailed}
		jobs := &fakeJobsRepo{
			getActiveByAppIDFn:      func(context.Context, int64) (*IngestionJob, error) { return nil, nil },
			getMostRecentInactiveFn: func(context.Context, int64) (*IngestionJob, error) { return previous, nil },
		}
		svc := newTestServiceWithJobs(t, jobs, nil, fixedNow)

		got, err := svc.GetAppJobsSummary(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Status != JobsSummaryStatusError {
			t.Errorf("status = %q, want error", got.Status)
		}
		if got.PreviousJob != previous {
			t.Errorf("previousJob = %+v, want %+v", got.PreviousJob, previous)
		}
	})

	t.Run("GetAppJobsSummary_lastCompleted_noCurrent_availableToSchedule", func(t *testing.T) {
		previous := &IngestionJob{ID: 99, Status: IngestionJobStatusCompleted}
		jobs := &fakeJobsRepo{
			getActiveByAppIDFn:      func(context.Context, int64) (*IngestionJob, error) { return nil, nil },
			getMostRecentInactiveFn: func(context.Context, int64) (*IngestionJob, error) { return previous, nil },
		}
		svc := newTestServiceWithJobs(t, jobs, nil, fixedNow)

		got, err := svc.GetAppJobsSummary(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Status != JobsSummaryStatusAvailableToSchedule {
			t.Errorf("status = %q, want available-to-schedule", got.Status)
		}
	})

	t.Run("GetAppJobsSummary_activeQueued_priorFailed_jobScheduled", func(t *testing.T) {
		current := &IngestionJob{ID: 1, Status: IngestionJobStatusQueued}
		previous := &IngestionJob{ID: 99, Status: IngestionJobStatusFailed}
		jobs := &fakeJobsRepo{
			getActiveByAppIDFn:      func(context.Context, int64) (*IngestionJob, error) { return current, nil },
			getMostRecentInactiveFn: func(context.Context, int64) (*IngestionJob, error) { return previous, nil },
		}
		svc := newTestServiceWithJobs(t, jobs, nil, fixedNow)

		got, err := svc.GetAppJobsSummary(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Status != JobsSummaryStatusJobScheduled {
			t.Errorf("status = %q, want job-scheduled (active wins over prior failed)", got.Status)
		}
	})

	t.Run("GetAppJobsSummary_activeRepoError_wraps", func(t *testing.T) {
		boom := errors.New("db down")
		jobs := &fakeJobsRepo{
			getActiveByAppIDFn: func(context.Context, int64) (*IngestionJob, error) { return nil, boom },
		}
		svc := newTestServiceWithJobs(t, jobs, nil, fixedNow)

		_, err := svc.GetAppJobsSummary(ctx, 7)
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "reviews: get app jobs summary") {
			t.Errorf("err message %q missing 'reviews: get app jobs summary'", err.Error())
		}
	})

	t.Run("GetAppJobsSummary_inactiveRepoError_wraps", func(t *testing.T) {
		boom := errors.New("db down")
		jobs := &fakeJobsRepo{
			getActiveByAppIDFn:      func(context.Context, int64) (*IngestionJob, error) { return nil, nil },
			getMostRecentInactiveFn: func(context.Context, int64) (*IngestionJob, error) { return nil, boom },
		}
		svc := newTestServiceWithJobs(t, jobs, nil, fixedNow)

		_, err := svc.GetAppJobsSummary(ctx, 7)
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want wrapped boom", err)
		}
	})

	t.Run("CountReviewsByAppID_delegatesToRepository", func(t *testing.T) {
		var calledWith int64
		fake := &fakeReviewsRepository{
			countByAppFn: func(_ context.Context, appID int64) (int64, error) {
				calledWith = appID
				return 42, nil
			},
		}
		svc := newTestService(t, fake, fixedNow)

		got, err := svc.CountReviewsByAppID(ctx, 7)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != 42 {
			t.Errorf("count = %d, want 42", got)
		}
		if calledWith != 7 {
			t.Errorf("repo called with appID=%d, want 7", calledWith)
		}
	})

	t.Run("CountReviewsByAppID_propagatesRepoError", func(t *testing.T) {
		boom := errors.New("db down")
		fake := &fakeReviewsRepository{
			countByAppFn: func(context.Context, int64) (int64, error) { return 0, boom },
		}
		svc := newTestService(t, fake, fixedNow)

		_, err := svc.CountReviewsByAppID(ctx, 7)
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want errors.Is boom", err)
		}
	})

	// ----- ProcessJob -----

	pageReview := func(extID string, score int) Review {
		return Review{
			ExternalID: extID,
			Author:     "Alice",
			Score:      score,
			Title:      "t",
			Body:       "b",
			Version:    "1",
			RawPayload: "{}",
			ReviewedAt: fixedNow,
		}
	}

	feedFromReviews := func(reviews []Review, nextPage *int) *itunes.ReviewFeed {
		raws := make([]itunes.RawReview, 0, len(reviews))
		for _, r := range reviews {
			raws = append(raws, itunes.RawReview{
				ID:      itunes.Labeled{Label: r.ExternalID},
				Author:  itunes.ReviewAuthor{Name: itunes.Labeled{Label: r.Author}},
				Rating:  itunes.Labeled{Label: strconv.Itoa(r.Score)},
				Title:   itunes.Labeled{Label: r.Title},
				Content: itunes.Labeled{Label: r.Body},
				Version: itunes.Labeled{Label: r.Version},
				Updated: itunes.Labeled{Label: r.ReviewedAt.Format(time.RFC3339)},
			})
		}
		return &itunes.ReviewFeed{Reviews: raws, NextPage: nextPage}
	}

	appleAppsSvc := func() *fakeAppsService {
		return &fakeAppsService{
			getByIDFn: func(_ context.Context, id int64) (*apps.App, error) {
				return &apps.App{ID: id, Provider: apps.ProviderApple, ExternalID: "ext-app-1"}, nil
			},
		}
	}

	t.Run("ProcessJob_mostRecent_terminatesOnWatermark", func(t *testing.T) {
		page1 := []Review{
			pageReview("a", 5),
			pageReview("b", 4),
			pageReview("c", 3), // watermark — should NOT be inserted
			pageReview("d", 2),
		}
		var fetchCalls int
		client := &fakeItunesClient{
			getFn: func(_ context.Context, p itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				fetchCalls++
				if p.Page != 1 {
					t.Errorf("page = %d, want 1 (should not fetch beyond watermark page)", p.Page)
				}
				return feedFromReviews(page1, intPtr(2)), nil
			},
		}

		var applyCalls int
		var gotInputs []CreateReviewInput
		var gotPage int
		var gotLastExt string
		jobs := &fakeJobsRepo{
			applyPageResultFn: func(_ context.Context, jobID int64, page int, lastExt string, inputs []CreateReviewInput) ([]Review, error) {
				applyCalls++
				gotPage = page
				gotLastExt = lastExt
				gotInputs = inputs
				return nil, nil
			},
		}
		svc := newTestServiceWithJobsAndApps(t, jobs, appleAppsSvc(), client, fixedNow)

		job := &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobModeMostRecent, LastProcessedReviewExternalID: "c"}
		if err := svc.ProcessJob(ctx, job); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fetchCalls != 1 {
			t.Errorf("fetch calls = %d, want 1", fetchCalls)
		}
		if applyCalls != 1 {
			t.Errorf("apply calls = %d, want 1", applyCalls)
		}
		if gotPage != 1 || gotLastExt != "b" {
			t.Errorf("applyPageResult got page=%d lastExt=%q, want 1/b", gotPage, gotLastExt)
		}
		if len(gotInputs) != 2 || gotInputs[0].ExternalID != "a" || gotInputs[1].ExternalID != "b" {
			t.Errorf("inserted inputs = %+v, want [a, b]", gotInputs)
		}
		for _, in := range gotInputs {
			if in.AppID != 7 {
				t.Errorf("input AppID = %d, want 7", in.AppID)
			}
		}
	})

	t.Run("ProcessJob_mostRecent_noWatermarkOnPage_continues", func(t *testing.T) {
		page1 := []Review{pageReview("a", 5), pageReview("b", 4)}
		page2 := []Review{pageReview("c", 3), pageReview("watermark", 2), pageReview("e", 1)}
		var fetchCalls int
		client := &fakeItunesClient{
			getFn: func(_ context.Context, p itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				fetchCalls++
				switch p.Page {
				case 1:
					return feedFromReviews(page1, intPtr(2)), nil
				case 2:
					return feedFromReviews(page2, intPtr(3)), nil
				default:
					t.Errorf("unexpected page %d", p.Page)
					return nil, nil
				}
			},
		}

		var applyCalls int
		jobs := &fakeJobsRepo{
			applyPageResultFn: func(_ context.Context, jobID int64, page int, lastExt string, inputs []CreateReviewInput) ([]Review, error) {
				applyCalls++
				switch applyCalls {
				case 1:
					if page != 1 || lastExt != "b" || len(inputs) != 2 {
						t.Errorf("apply 1: page=%d lastExt=%q n=%d, want 1/b/2", page, lastExt, len(inputs))
					}
				case 2:
					if page != 2 || lastExt != "c" || len(inputs) != 1 || inputs[0].ExternalID != "c" {
						t.Errorf("apply 2: page=%d lastExt=%q inputs=%+v, want 2/c/[c]", page, lastExt, inputs)
					}
				}
				return nil, nil
			},
		}
		svc := newTestServiceWithJobsAndApps(t, jobs, appleAppsSvc(), client, fixedNow)

		job := &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobModeMostRecent, LastProcessedReviewExternalID: "watermark"}
		if err := svc.ProcessJob(ctx, job); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fetchCalls != 2 {
			t.Errorf("fetch calls = %d, want 2", fetchCalls)
		}
		if applyCalls != 2 {
			t.Errorf("apply calls = %d, want 2", applyCalls)
		}
	})

	t.Run("ProcessJob_fullScan_walksUntilNextPageZero", func(t *testing.T) {
		page1 := []Review{pageReview("a", 5)}
		page2 := []Review{pageReview("b", 4)}
		page3 := []Review{pageReview("c", 3)}
		var fetchCalls int
		client := &fakeItunesClient{
			getFn: func(_ context.Context, p itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				fetchCalls++
				switch p.Page {
				case 1:
					return feedFromReviews(page1, intPtr(2)), nil
				case 2:
					return feedFromReviews(page2, intPtr(3)), nil
				case 3:
					return feedFromReviews(page3, nil), nil // nextPage=0
				default:
					t.Errorf("unexpected page %d", p.Page)
					return nil, nil
				}
			},
		}

		var applyCalls int
		jobs := &fakeJobsRepo{
			applyPageResultFn: func(_ context.Context, jobID int64, page int, lastExt string, inputs []CreateReviewInput) ([]Review, error) {
				applyCalls++
				return nil, nil
			},
		}
		svc := newTestServiceWithJobsAndApps(t, jobs, appleAppsSvc(), client, fixedNow)

		job := &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobModeFullScan}
		if err := svc.ProcessJob(ctx, job); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fetchCalls != 3 || applyCalls != 3 {
			t.Errorf("fetch=%d apply=%d, want 3/3", fetchCalls, applyCalls)
		}
	})

	t.Run("ProcessJob_emptyPage_terminates", func(t *testing.T) {
		var applyCalls int
		client := &fakeItunesClient{
			getFn: func(context.Context, itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				return &itunes.ReviewFeed{Reviews: nil}, nil
			},
		}
		jobs := &fakeJobsRepo{
			applyPageResultFn: func(context.Context, int64, int, string, []CreateReviewInput) ([]Review, error) {
				applyCalls++
				return nil, nil
			},
		}
		svc := newTestServiceWithJobsAndApps(t, jobs, appleAppsSvc(), client, fixedNow)

		if err := svc.ProcessJob(ctx, &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobModeFullScan}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if applyCalls != 0 {
			t.Errorf("apply calls = %d, want 0", applyCalls)
		}
	})

	t.Run("ProcessJob_nextPageEqualsCurrentPage_terminates", func(t *testing.T) {
		var fetchCalls int
		client := &fakeItunesClient{
			getFn: func(_ context.Context, p itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				fetchCalls++
				// Self-loop: provider hands back the same page as next.
				return feedFromReviews([]Review{pageReview("a", 5)}, intPtr(p.Page)), nil
			},
		}
		var applyCalls int
		jobs := &fakeJobsRepo{
			applyPageResultFn: func(context.Context, int64, int, string, []CreateReviewInput) ([]Review, error) {
				applyCalls++
				return nil, nil
			},
		}
		svc := newTestServiceWithJobsAndApps(t, jobs, appleAppsSvc(), client, fixedNow)

		job := &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobModeFullScan, LastProcessedPage: 10}
		if err := svc.ProcessJob(ctx, job); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fetchCalls != 1 {
			t.Errorf("fetch calls = %d, want 1 (must not loop when nextPage does not advance)", fetchCalls)
		}
		if applyCalls != 1 {
			t.Errorf("apply calls = %d, want 1", applyCalls)
		}
	})

	t.Run("ProcessJob_nextPageLessThanCurrentPage_terminates", func(t *testing.T) {
		var fetchCalls int
		client := &fakeItunesClient{
			getFn: func(_ context.Context, p itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				fetchCalls++
				// Backward link: provider points next at an earlier page.
				return feedFromReviews([]Review{pageReview("a", 5)}, intPtr(p.Page-1)), nil
			},
		}
		var applyCalls int
		jobs := &fakeJobsRepo{
			applyPageResultFn: func(context.Context, int64, int, string, []CreateReviewInput) ([]Review, error) {
				applyCalls++
				return nil, nil
			},
		}
		svc := newTestServiceWithJobsAndApps(t, jobs, appleAppsSvc(), client, fixedNow)

		job := &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobModeFullScan, LastProcessedPage: 10}
		if err := svc.ProcessJob(ctx, job); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fetchCalls != 1 {
			t.Errorf("fetch calls = %d, want 1 (must not loop when nextPage moves backward)", fetchCalls)
		}
		if applyCalls != 1 {
			t.Errorf("apply calls = %d, want 1", applyCalls)
		}
	})

	t.Run("ProcessJob_resumesFromLastProcessedPage", func(t *testing.T) {
		var firstPageFetched int
		client := &fakeItunesClient{
			getFn: func(_ context.Context, p itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				if firstPageFetched == 0 {
					firstPageFetched = p.Page
				}
				return feedFromReviews([]Review{pageReview("x", 5)}, nil), nil
			},
		}
		jobs := &fakeJobsRepo{
			applyPageResultFn: func(context.Context, int64, int, string, []CreateReviewInput) ([]Review, error) {
				return nil, nil
			},
		}
		svc := newTestServiceWithJobsAndApps(t, jobs, appleAppsSvc(), client, fixedNow)

		job := &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobModeFullScan, LastProcessedPage: 4}
		if err := svc.ProcessJob(ctx, job); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if firstPageFetched != 4 {
			t.Errorf("first fetched page = %d, want 4", firstPageFetched)
		}
	})

	t.Run("ProcessJob_repositoryError_propagates", func(t *testing.T) {
		client := &fakeItunesClient{
			getFn: func(context.Context, itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				return feedFromReviews([]Review{pageReview("a", 5)}, nil), nil
			},
		}
		boom := errors.New("apply down")
		jobs := &fakeJobsRepo{
			applyPageResultFn: func(context.Context, int64, int, string, []CreateReviewInput) ([]Review, error) {
				return nil, boom
			},
		}
		svc := newTestServiceWithJobsAndApps(t, jobs, appleAppsSvc(), client, fixedNow)

		err := svc.ProcessJob(ctx, &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobModeFullScan})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "reviews: process job 11: apply page 1") {
			t.Errorf("err message %q missing 'reviews: process job 11: apply page 1'", err.Error())
		}
	})

	t.Run("ProcessJob_providerError_propagates", func(t *testing.T) {
		boom := &itunes.HTTPError{Status: 500, Body: "boom"}
		client := &fakeItunesClient{
			getFn: func(context.Context, itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				return nil, boom
			},
		}
		jobs := &fakeJobsRepo{}
		svc := newTestServiceWithJobsAndApps(t, jobs, appleAppsSvc(), client, fixedNow)

		err := svc.ProcessJob(ctx, &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobModeFullScan})
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if !strings.Contains(err.Error(), "reviews: process job 11: fetch page 1") {
			t.Errorf("err message %q missing 'reviews: process job 11: fetch page 1'", err.Error())
		}
	})

	t.Run("ProcessJob_unknownMode_errors", func(t *testing.T) {
		client := &fakeItunesClient{
			getFn: func(context.Context, itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				return feedFromReviews([]Review{pageReview("a", 5)}, nil), nil
			},
		}
		jobs := &fakeJobsRepo{}
		svc := newTestServiceWithJobsAndApps(t, jobs, appleAppsSvc(), client, fixedNow)

		err := svc.ProcessJob(ctx, &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobMode("garbage")})
		if err == nil || !strings.Contains(err.Error(), "garbage") {
			t.Errorf("err = %v, want message containing 'garbage'", err)
		}
	})

	t.Run("ProcessJob_appLookupError_propagates", func(t *testing.T) {
		boom := errors.New("apps down")
		jobs := &fakeJobsRepo{}
		appsSvc := &fakeAppsService{
			getByIDFn: func(context.Context, int64) (*apps.App, error) { return nil, boom },
		}
		svc := newTestServiceWithJobsAndApps(t, jobs, appsSvc, &fakeItunesClient{}, fixedNow)

		err := svc.ProcessJob(ctx, &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobModeFullScan})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want wrapped boom", err)
		}
		if !strings.Contains(err.Error(), "reviews: process job 11") {
			t.Errorf("err message %q missing 'reviews: process job 11'", err.Error())
		}
	})

	t.Run("ProcessJob_appMissing_returnsErrAppNotFound", func(t *testing.T) {
		jobs := &fakeJobsRepo{}
		appsSvc := &fakeAppsService{
			getByIDFn: func(context.Context, int64) (*apps.App, error) { return nil, nil },
		}
		svc := newTestServiceWithJobsAndApps(t, jobs, appsSvc, &fakeItunesClient{}, fixedNow)

		err := svc.ProcessJob(ctx, &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobModeFullScan})
		if !errors.Is(err, ErrAppNotFound) {
			t.Errorf("err = %v, want errors.Is ErrAppNotFound", err)
		}
	})

	t.Run("ProcessJob_contextCanceled_returnsCtxError", func(t *testing.T) {
		cancelCtx, cancel := context.WithCancel(ctx)
		var fetchCalls int
		client := &fakeItunesClient{
			getFn: func(_ context.Context, p itunes.GetReviewsParams) (*itunes.ReviewFeed, error) {
				fetchCalls++
				// Cancel after the first fetch so the second iteration's
				// ctx.Err() check trips before fetching page 2.
				cancel()
				return feedFromReviews([]Review{pageReview("a", 5)}, intPtr(2)), nil
			},
		}
		jobs := &fakeJobsRepo{
			applyPageResultFn: func(context.Context, int64, int, string, []CreateReviewInput) ([]Review, error) {
				return nil, nil
			},
		}
		svc := newTestServiceWithJobsAndApps(t, jobs, appleAppsSvc(), client, fixedNow)

		err := svc.ProcessJob(cancelCtx, &IngestionJob{ID: 11, AppID: 7, Mode: IngestionJobModeFullScan})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want wrapped context.Canceled", err)
		}
		if fetchCalls != 1 {
			t.Errorf("fetch calls = %d, want 1 (loop should exit before second fetch)", fetchCalls)
		}
	})
}

