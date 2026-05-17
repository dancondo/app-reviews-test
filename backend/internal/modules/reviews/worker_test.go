package reviews

import (
	"context"
	"errors"
	"testing"
	"time"

	"runway/backend/internal/modules/apps"
	"runway/backend/internal/shared/providers/itunes"
)

type fakeJobsRepoForWorker struct {
	claims        []*IngestionJob
	claimErr      error
	claimCalls    int
	completedIDs  []int64
	failedReasons map[int64]string
}

func (f *fakeJobsRepoForWorker) CreateJob(context.Context, int64, IngestionJobMode, time.Time, string) (*IngestionJob, error) {
	return nil, nil
}
func (f *fakeJobsRepoForWorker) GetJobByID(context.Context, int64) (*IngestionJob, error) {
	return nil, nil
}
func (f *fakeJobsRepoForWorker) GetActiveJobByAppID(context.Context, int64) (*IngestionJob, error) {
	return nil, nil
}
func (f *fakeJobsRepoForWorker) GetMostRecentInactiveJobByAppID(context.Context, int64) (*IngestionJob, error) {
	return nil, nil
}
func (f *fakeJobsRepoForWorker) HasCompletedJob(context.Context, int64) (bool, error) {
	return false, nil
}
func (f *fakeJobsRepoForWorker) ClaimNextQueuedJob(context.Context) (*IngestionJob, error) {
	idx := f.claimCalls
	f.claimCalls++
	if idx < len(f.claims) {
		return f.claims[idx], nil
	}
	if f.claimErr != nil {
		return nil, f.claimErr
	}
	return nil, nil
}
func (f *fakeJobsRepoForWorker) ReclaimOrphanedJobs(context.Context) ([]int64, error) {
	return nil, nil
}
func (f *fakeJobsRepoForWorker) ApplyPageResult(context.Context, int64, int, string, []CreateReviewInput) ([]Review, error) {
	return nil, nil
}
func (f *fakeJobsRepoForWorker) MarkJobCompleted(_ context.Context, id int64) error {
	f.completedIDs = append(f.completedIDs, id)
	return nil
}
func (f *fakeJobsRepoForWorker) MarkJobFailed(_ context.Context, id int64, reason string) error {
	if f.failedReasons == nil {
		f.failedReasons = map[int64]string{}
	}
	f.failedReasons[id] = reason
	return nil
}

type fakeSvcForWorker struct {
	processFn func(ctx context.Context, job *IngestionJob) error
	calls     []*IngestionJob
}

func (f *fakeSvcForWorker) GetRecentReviewsByAppID(context.Context, int64, int, int, RecentRange) ([]Review, error) {
	return nil, nil
}
func (f *fakeSvcForWorker) CreateReview(context.Context, CreateReviewInput) (*Review, error) {
	return nil, nil
}
func (f *fakeSvcForWorker) FetchReviewsFromProvider(context.Context, apps.Provider, string, int) ([]Review, int, int, error) {
	return nil, 0, 0, nil
}
func (f *fakeSvcForWorker) EnqueueScan(context.Context, int64, time.Time) (*IngestionJob, bool, error) {
	return nil, false, nil
}
func (f *fakeSvcForWorker) GetAppJobsSummary(context.Context, int64) (*AppJobsSummary, error) {
	return nil, nil
}
func (f *fakeSvcForWorker) CountReviewsByAppID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (f *fakeSvcForWorker) ProcessJob(ctx context.Context, job *IngestionJob) error {
	f.calls = append(f.calls, job)
	if f.processFn == nil {
		return nil
	}
	return f.processFn(ctx, job)
}

// Compile-time assertions that the fakes satisfy the interfaces they're
// substituted for — keeps the test file honest if the interfaces grow.
var (
	_ IngestionJobsRepository = (*fakeJobsRepoForWorker)(nil)
	_ ReviewsService          = (*fakeSvcForWorker)(nil)
	_ itunes.Client           = (*fakeItunesClient)(nil)
)

func TestWorker(t *testing.T) {
	ctx := context.Background()

	t.Run("Drain_emptyQueue_doesNothing", func(t *testing.T) {
		jobs := &fakeJobsRepoForWorker{}
		svc := &fakeSvcForWorker{}
		w := NewWorker(svc, jobs, time.Hour)

		w.drain(ctx)

		if len(svc.calls) != 0 {
			t.Errorf("ProcessJob calls = %d, want 0", len(svc.calls))
		}
		if len(jobs.completedIDs) != 0 {
			t.Errorf("MarkJobCompleted calls = %d, want 0", len(jobs.completedIDs))
		}
		if len(jobs.failedReasons) != 0 {
			t.Errorf("MarkJobFailed calls = %d, want 0", len(jobs.failedReasons))
		}
	})

	t.Run("Drain_oneJob_processesAndCompletes", func(t *testing.T) {
		job := &IngestionJob{ID: 42, AppID: 7, Mode: IngestionJobModeMostRecent}
		jobs := &fakeJobsRepoForWorker{claims: []*IngestionJob{job}}
		svc := &fakeSvcForWorker{}
		w := NewWorker(svc, jobs, time.Hour)

		w.drain(ctx)

		if len(svc.calls) != 1 || svc.calls[0] != job {
			t.Errorf("ProcessJob calls = %+v, want one call with job %+v", svc.calls, job)
		}
		if len(jobs.completedIDs) != 1 || jobs.completedIDs[0] != 42 {
			t.Errorf("MarkJobCompleted ids = %v, want [42]", jobs.completedIDs)
		}
		if len(jobs.failedReasons) != 0 {
			t.Errorf("MarkJobFailed should not be called, got %v", jobs.failedReasons)
		}
	})

	t.Run("Drain_oneJob_processError_marksFailed", func(t *testing.T) {
		job := &IngestionJob{ID: 99, AppID: 7, Mode: IngestionJobModeFullScan}
		jobs := &fakeJobsRepoForWorker{claims: []*IngestionJob{job}}
		svc := &fakeSvcForWorker{
			processFn: func(context.Context, *IngestionJob) error {
				return errors.New("boom")
			},
		}
		w := NewWorker(svc, jobs, time.Hour)

		w.drain(ctx)

		if len(svc.calls) != 1 {
			t.Errorf("ProcessJob calls = %d, want 1", len(svc.calls))
		}
		if got := jobs.failedReasons[99]; got != "boom" {
			t.Errorf("MarkJobFailed[99] = %q, want %q", got, "boom")
		}
		if len(jobs.completedIDs) != 0 {
			t.Errorf("MarkJobCompleted should not be called, got %v", jobs.completedIDs)
		}
	})

	t.Run("Drain_multipleJobs_drainsAll", func(t *testing.T) {
		j1 := &IngestionJob{ID: 1, AppID: 10}
		j2 := &IngestionJob{ID: 2, AppID: 11}
		j3 := &IngestionJob{ID: 3, AppID: 12}
		jobs := &fakeJobsRepoForWorker{claims: []*IngestionJob{j1, j2, j3}}
		svc := &fakeSvcForWorker{}
		w := NewWorker(svc, jobs, time.Hour)

		w.drain(ctx)

		if len(svc.calls) != 3 {
			t.Fatalf("ProcessJob calls = %d, want 3", len(svc.calls))
		}
		for i, want := range []*IngestionJob{j1, j2, j3} {
			if svc.calls[i] != want {
				t.Errorf("ProcessJob call %d = %+v, want %+v", i, svc.calls[i], want)
			}
		}
		if len(jobs.completedIDs) != 3 ||
			jobs.completedIDs[0] != 1 || jobs.completedIDs[1] != 2 || jobs.completedIDs[2] != 3 {
			t.Errorf("MarkJobCompleted ids = %v, want [1 2 3]", jobs.completedIDs)
		}
		if len(jobs.failedReasons) != 0 {
			t.Errorf("MarkJobFailed should not be called, got %v", jobs.failedReasons)
		}
	})

	t.Run("Drain_claimError_logsAndReturns", func(t *testing.T) {
		jobs := &fakeJobsRepoForWorker{claimErr: errors.New("db down")}
		svc := &fakeSvcForWorker{}
		w := NewWorker(svc, jobs, time.Hour)

		w.drain(ctx)

		if len(svc.calls) != 0 {
			t.Errorf("ProcessJob calls = %d, want 0", len(svc.calls))
		}
		if jobs.claimCalls != 1 {
			t.Errorf("claim calls = %d, want 1 (should return on first error)", jobs.claimCalls)
		}
	})

	t.Run("Drain_contextCanceled_stopsLoop", func(t *testing.T) {
		cancelCtx, cancel := context.WithCancel(ctx)
		j1 := &IngestionJob{ID: 1, AppID: 10}
		j2 := &IngestionJob{ID: 2, AppID: 11}
		jobs := &fakeJobsRepoForWorker{claims: []*IngestionJob{j1, j2}}
		svc := &fakeSvcForWorker{
			processFn: func(context.Context, *IngestionJob) error {
				cancel()
				return nil
			},
		}
		w := NewWorker(svc, jobs, time.Hour)

		w.drain(cancelCtx)

		if len(svc.calls) != 1 {
			t.Errorf("ProcessJob calls = %d, want 1 (loop should exit after cancel)", len(svc.calls))
		}
		if jobs.claimCalls != 1 {
			t.Errorf("claim calls = %d, want 1 (second claim should not happen)", jobs.claimCalls)
		}
	})

	t.Run("Run_contextCancel_exitsWithinTwoTicks", func(t *testing.T) {
		jobs := &fakeJobsRepoForWorker{}
		svc := &fakeSvcForWorker{}
		w := NewWorker(svc, jobs, 10*time.Millisecond)

		runCtx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			w.Run(runCtx)
			close(done)
		}()

		time.Sleep(5 * time.Millisecond)
		cancel()

		select {
		case <-done:
		case <-time.After(30 * time.Millisecond):
			t.Fatal("Run did not exit within 30ms of cancel")
		}
	})
}
