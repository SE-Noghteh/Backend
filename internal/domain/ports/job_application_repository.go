package ports

import (
	"context"

	"zedlancer/backend/internal/domain/entities"
)

type JobApplicationRepository interface {
	Submit(ctx context.Context, seekerID, postingID uint64, message string) (*entities.JobApplication, error)
	ListByJobSeeker(ctx context.Context, seekerID uint64, filters entities.JobSeekerJobApplicationFilters) (*entities.JobSeekerJobApplicationPage, error)
	GetByJobSeeker(ctx context.Context, seekerID, applicationID uint64) (*entities.JobSeekerJobApplication, error)
	GetOwned(context.Context, uint64, uint64) (*entities.OwnedApplicant, error)
	OwnedApplicantID(context.Context, uint64, uint64) (uint64, error)
	ListOwned(ctx context.Context, employerID uint64, filters entities.JobApplicationFilters) (*entities.JobApplicationPage, error)
	Decide(ctx context.Context, employerID, applicationID uint64, status entities.JobApplicationStatus) (*entities.JobApplication, error)
}
