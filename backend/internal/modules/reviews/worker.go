package reviews

import (
	"context"
	"log"
	"time"
)

// Worker drains queued ingestion jobs FIFO on a fixed tick interval. It owns
// no timer logic beyond the ticker — crash recovery for orphaned `processing`
// rows is the boot reaper's job (see jobs_repository.ReclaimOrphanedJobs).
type Worker struct {
	svc      ReviewsService
	jobs     IngestionJobsRepository
	interval time.Duration
}

func NewWorker(svc ReviewsService, jobs IngestionJobsRepository, interval time.Duration) *Worker {
	return &Worker{svc: svc, jobs: jobs, interval: interval}
}

// Run blocks until ctx is canceled. Intended to be launched as
// `go worker.Run(ctx)` from main.go after the boot reaper has cleaned up
// orphans.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.drain(ctx)
		}
	}
}

// drain pulls queued jobs until the queue is empty. Each iteration runs one
// full job to completion (or failure) before fetching the next. Internal
// errors are logged rather than returned — propagating would kill the
// goroutine on a transient DB hiccup, which is exactly what the boot reaper
// exists to recover from.
func (w *Worker) drain(ctx context.Context) {
	for {
		if err := ctx.Err(); err != nil {
			return
		}

		job, err := w.jobs.ClaimNextQueuedJob(ctx)
		if err != nil {
			log.Printf("reviews worker: claim failed: %v", err)
			return
		}
		if job == nil {
			return
		}

		if err := w.svc.ProcessJob(ctx, job); err != nil {
			if markErr := w.jobs.MarkJobFailed(ctx, job.ID, err.Error()); markErr != nil {
				log.Printf("reviews worker: mark failed for job %d: %v (original error: %v)", job.ID, markErr, err)
			}
			continue
		}
		if err := w.jobs.MarkJobCompleted(ctx, job.ID); err != nil {
			log.Printf("reviews worker: mark completed for job %d: %v", job.ID, err)
		}
	}
}
