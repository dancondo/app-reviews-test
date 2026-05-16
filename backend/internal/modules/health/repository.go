package health

import (
	"context"
	"database/sql"
	"time"
)

type healthRepository struct {
	db *sql.DB
}

type HealthRepository interface {
	GetDBHealth(ctx context.Context) (bool, error)
}

func NewHealthRepository(db *sql.DB) HealthRepository {
	return &healthRepository{db: db}
}

func (r *healthRepository) GetDBHealth(ctx context.Context) (bool, error) {
	dbCtx, dbCancel := context.WithTimeout(ctx, 2*time.Second)
	defer dbCancel()

	err := r.db.PingContext(dbCtx)

	if err != nil {
		return false, err
	}

	return true, nil
}
