package health

import (
	"context"
	"database/sql"
	"time"
)

// ReviewsRepository interacts with Postgres.
// db is intentionally unexported.
type HealthRepository struct {
	db *sql.DB
}

func NewHealthRepository(db *sql.DB) *HealthRepository {
	return &HealthRepository{db: db}
}

func (r *HealthRepository) GetDBHealth(ctx context.Context) (bool, error) {
	dbCtx, dbCancel := context.WithTimeout(ctx, 2*time.Second)
	defer dbCancel()

	err := r.db.PingContext(dbCtx)

	if err != nil {
		return false, err
	}

	return true, nil
}
