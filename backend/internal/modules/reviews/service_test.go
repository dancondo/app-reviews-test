package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"runway/backend/internal/modules/apps"
	"runway/backend/internal/shared/providers/itunes"
)

type fakeReviewsRepository struct {
	getFn    func(ctx context.Context, appID int64, count, offset int, from, until time.Time) ([]Review, error)
	createFn func(ctx context.Context, in CreateReviewInput) (*Review, error)
}

func (f *fakeReviewsRepository) GetAppReviewsByDateRange(
	ctx context.Context, appID int64, count, offset int, from, until time.Time,
) ([]Review, error) {
	return f.getFn(ctx, appID, count, offset, from, until)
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
		// getFn left nil — would panic if invoked, which is the assertion.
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
}
