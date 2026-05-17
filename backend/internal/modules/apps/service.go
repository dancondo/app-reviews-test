package apps

import (
	"context"
	"errors"
	"fmt"
)

var ErrInvalidProvider = errors.New("apps: invalid provider")

type AppsService interface {
	GetAllApps(ctx context.Context, limit, offset int) ([]App, error)
	GetAppByID(ctx context.Context, id int64) (*App, error)
	GetAppByExternalID(ctx context.Context, provider Provider, externalID string) (*App, error)
	GetAppBySlug(ctx context.Context, slug string) (*App, error)
	CreateApp(ctx context.Context, name, externalID string, provider Provider) (*App, error)
}

type appsService struct {
	repository AppsRepository
}

// NewService instantiates the apps service with required infrastructure dependencies
func NewService(repository AppsRepository) AppsService {
	return &appsService{
		repository: repository,
	}
}

func (s *appsService) GetAllApps(ctx context.Context, limit, offset int) ([]App, error) {
	return s.repository.GetAllApps(ctx, limit, offset)
}

func (s *appsService) GetAppByID(ctx context.Context, id int64) (*App, error) {
	return s.repository.GetAppByID(ctx, id)
}

func (s *appsService) GetAppByExternalID(ctx context.Context, provider Provider, externalID string) (*App, error) {
	if !provider.valid() {
		return nil, ErrInvalidProvider
	}
	return s.repository.GetAppByExternalID(ctx, provider, externalID)
}

func (s *appsService) GetAppBySlug(ctx context.Context, slug string) (*App, error) {
	return s.repository.GetAppBySlug(ctx, slug)
}

// CreateApp generates the slug as "{provider}-{externalId}" and persists.
func (s *appsService) CreateApp(ctx context.Context, name, externalID string, provider Provider) (*App, error) {
	if !provider.valid() {
		return nil, ErrInvalidProvider
	}
	slug := fmt.Sprintf("%s-%s", provider, externalID)
	return s.repository.CreateApp(ctx, name, externalID, provider, slug)
}
