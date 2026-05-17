package apps

import (
	"context"
	"errors"
	"fmt"
	"strings"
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

// CreateApp generates the slug as "{provider}-{externalId}-{slugifyName(name)}"
// and persists. If the name has no ASCII alphanumerics, the trailing segment is
// omitted and the slug falls back to "{provider}-{externalId}".
func (s *appsService) CreateApp(ctx context.Context, name, externalID string, provider Provider) (*App, error) {
	if !provider.valid() {
		return nil, ErrInvalidProvider
	}
	slug := fmt.Sprintf("%s-%s", provider, externalID)
	if nameSlug := slugifyName(name); nameSlug != "" {
		slug = slug + "-" + nameSlug
	}
	return s.repository.CreateApp(ctx, name, externalID, provider, slug)
}

// slugifyName converts a display name into a URL-safe slug segment: lowercased
// ASCII alphanumerics are kept, everything else (whitespace, punctuation, non-ASCII)
// becomes a dash, repeats are collapsed, and edge dashes are trimmed. Returns the
// empty string when the input contains no ASCII alphanumerics.
func slugifyName(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	lastDash := true
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}
