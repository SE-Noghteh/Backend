package ports

import (
	"context"

	"zedlancer/backend/internal/domain/entities"
)

type JobApplicationRepository interface {
	Submit(ctx context.Context, seekerID, postingID uint64, message string) (*entities.JobApplication, error)
	ListOwned(ctx context.Context, employerID uint64, filters entities.JobApplicationFilters) (*entities.JobApplicationPage, error)
	Decide(ctx context.Context, employerID, applicationID uint64, status entities.JobApplicationStatus) (*entities.JobApplication, error)
}
