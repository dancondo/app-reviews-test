package health

import (
	"context"
)

type HealthService struct {
	repository *HealthRepository
}

// NewService instantiates the health service with required infrastructure dependencies
func NewService(repository *HealthRepository) *HealthService {
	return &HealthService{
		repository: repository,
	}
}

// GetDBHealth gets the database status
func (s *HealthService) GetDBHealth(ctx context.Context) DependencyHealth {
	healthy, err := s.repository.GetDBHealth(ctx)

	return DependencyHealth{
		Name:    "DB",
		Healthy: healthy,
		Error:   err.Error(),
	}
}
