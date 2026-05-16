package health

import (
	"context"
	"database/sql"
	"time"
)

type HealthService struct {
	db *sql.DB
}

// NewService instantiates the health service with required infrastructure dependencies
func NewService(db *sql.DB) *HealthService {
	return &HealthService{
		db: db,
	}
}

// GetDBHealth gets the database status
func (s *HealthService) GetDBHealth(ctx context.Context) DependencyHealth {
	dependencyHealth := DependencyHealth{
		Name:    "DB",
		Healthy: true,
	}

	dbCtx, dbCancel := context.WithTimeout(ctx, 2*time.Second)
	defer dbCancel()

	err := s.db.PingContext(dbCtx)

	if err != nil {
		dependencyHealth.Healthy = false
		dependencyHealth.Error = err.Error()
	}

	return dependencyHealth
}
