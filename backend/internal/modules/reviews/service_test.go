package reviews

import (
	"context"
	"errors"
	"testing"
	"time"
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

func newTestService(t *testing.T, fake *fakeReviewsRepository, fixedNow time.Time) *reviewsService {
	t.Helper()
	return &reviewsService{
		repository: fake,
		now:        func() time.Time { return fixedNow },
	}
}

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
}
