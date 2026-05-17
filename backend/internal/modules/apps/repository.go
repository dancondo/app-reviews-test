package apps

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const (
	queryGetAllApps = `SELECT id, slug, name, provider, external_id
    FROM apps
   ORDER BY id ASC
   LIMIT $1 OFFSET $2`

	queryGetAppByID = `SELECT id, slug, name, provider, external_id
    FROM apps
   WHERE id = $1`

	queryGetAppByExternalID = `SELECT id, slug, name, provider, external_id
    FROM apps
   WHERE provider = $1 AND external_id = $2`

	queryGetAppBySlug = `SELECT id, slug, name, provider, external_id
    FROM apps
   WHERE slug = $1`

	queryCreateApp = `INSERT INTO apps (slug, name, provider, external_id)
     VALUES ($1, $2, $3, $4)
  RETURNING id`
)

type AppsRepository interface {
	GetAllApps(ctx context.Context, limit, offset int) ([]App, error)
	GetAppByID(ctx context.Context, id int64) (*App, error)
	GetAppByExternalID(ctx context.Context, provider Provider, externalID string) (*App, error)
	GetAppBySlug(ctx context.Context, slug string) (*App, error)
	CreateApp(ctx context.Context, name, externalID string, provider Provider, slug string) (*App, error)
}

type appsRepository struct {
	db *sql.DB
}

func NewAppsRepository(db *sql.DB) AppsRepository {
	return &appsRepository{db: db}
}

var _ AppsRepository = (*appsRepository)(nil)

func (r *appsRepository) GetAllApps(ctx context.Context, limit, offset int) ([]App, error) {
	rows, err := r.db.QueryContext(ctx, queryGetAllApps, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("apps: get all: %w", err)
	}
	defer rows.Close()

	apps := []App{}
	for rows.Next() {
		var a App
		if err := rows.Scan(&a.ID, &a.Slug, &a.Name, &a.Provider, &a.ExternalID); err != nil {
			return nil, fmt.Errorf("apps: get all: %w", err)
		}
		apps = append(apps, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("apps: get all: %w", err)
	}
	return apps, nil
}

func (r *appsRepository) GetAppByID(ctx context.Context, id int64) (*App, error) {
	var a App
	err := r.db.QueryRowContext(ctx, queryGetAppByID, id).
		Scan(&a.ID, &a.Slug, &a.Name, &a.Provider, &a.ExternalID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("apps: get by id: %w", err)
	}
	return &a, nil
}

func (r *appsRepository) GetAppByExternalID(ctx context.Context, provider Provider, externalID string) (*App, error) {
	var a App
	err := r.db.QueryRowContext(ctx, queryGetAppByExternalID, provider, externalID).
		Scan(&a.ID, &a.Slug, &a.Name, &a.Provider, &a.ExternalID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("apps: get by external id: %w", err)
	}
	return &a, nil
}

func (r *appsRepository) GetAppBySlug(ctx context.Context, slug string) (*App, error) {
	var a App
	err := r.db.QueryRowContext(ctx, queryGetAppBySlug, slug).
		Scan(&a.ID, &a.Slug, &a.Name, &a.Provider, &a.ExternalID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("apps: get by slug: %w", err)
	}
	return &a, nil
}

func (r *appsRepository) CreateApp(ctx context.Context, name, externalID string, provider Provider, slug string) (*App, error) {
	var id int64
	if err := r.db.QueryRowContext(ctx, queryCreateApp, slug, name, provider, externalID).Scan(&id); err != nil {
		return nil, fmt.Errorf("apps: create: %w", err)
	}
	return &App{
		ID:         id,
		Slug:       slug,
		Name:       name,
		Provider:   provider,
		ExternalID: externalID,
	}, nil
}
