package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"runway/backend/internal/app"
	"runway/backend/internal/modules/apps"
	"runway/backend/internal/modules/health"
	"runway/backend/internal/modules/reviews"
	"runway/backend/internal/shared/config"
	"runway/backend/internal/shared/database"
	"runway/backend/internal/shared/providers/itunes"
)

func main() {
	cfg := config.Load()

	db, err := database.NewPostgres(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()
	log.Println("database: connected and schema applied")

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	healthRepository := health.NewHealthRepository(db)
	healthService := health.NewService(healthRepository)

	appsRepository := apps.NewAppsRepository(db)
	appsService := apps.NewService(appsRepository)

	jobsRepo := reviews.NewIngestionJobsRepository(db)
	reviewsRepo := reviews.NewReviewsRepository(db)
	itunesClient := itunes.NewClient(cfg.ItunesBaseURL, nil)
	reviewsService := reviews.NewService(reviewsRepo, itunesClient, jobsRepo, appsService)

	// Boot-time reaper (§3 in docs/plans/reviews-worker/README.md): reset any
	// orphan 'processing' rows from a previous crash back to 'queued' before
	// the worker starts. Single-replica assumption — see the README's
	// Known limitation.
	if reclaimed, err := jobsRepo.ReclaimOrphanedJobs(ctx); err != nil {
		log.Fatalf("reclaim orphaned ingestion jobs: %v", err)
	} else if len(reclaimed) > 0 {
		log.Printf("reclaimed %d orphaned ingestion job(s): %v", len(reclaimed), reclaimed)
	}

	worker := reviews.NewWorker(reviewsService, jobsRepo, 5*time.Second)
	go worker.Run(ctx)

	router := app.NewRouter(healthService, appsService, reviewsService)

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  cfg.HTTPTimeout,
		WriteTimeout: cfg.HTTPTimeout,
	}

	go func() {
		log.Printf("server: listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("server: shutting down")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("server: shutdown error: %v", err)
	}
}
