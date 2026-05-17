package health

import (
	"context"
)

type HealthService interface {
	GetDBHealth(ctx context.Context) DependencyHealth
}

type healthService struct {
	repository HealthRepository
}

// NewService instantiates the health service with required infrastructure dependencies
func NewService(repository HealthRepository) HealthService {
	return &healthService{
		repository: repository,
	}
}

// GetDBHealth gets the database status
func (s *healthService) GetDBHealth(ctx context.Context) DependencyHealth {
	healthy, err := s.repository.GetDBHealth(ctx)

	errStr := ""
	if err != nil {
		errStr = err.Error()
	}

	return DependencyHealth{
		Name:    "DB",
		Healthy: healthy,
		Error:   errStr,
	}
}
