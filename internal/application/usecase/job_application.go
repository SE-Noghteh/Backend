package usecase

import (
	"context"

	"zedlancer/backend/internal/domain/entities"
)

type JobApplicationService interface {
	SubmitApplication(ctx context.Context, seekerID, postingID uint64, message string) (*entities.JobApplication, error)
	ListJobSeekerApplications(ctx context.Context, seekerID uint64, filters entities.JobSeekerJobApplicationFilters) (*entities.JobSeekerJobApplicationPage, error)
	GetJobSeekerApplication(ctx context.Context, seekerID, applicationID uint64) (*entities.JobSeekerJobApplication, error)
	ListApplications(ctx context.Context, token string, filters entities.JobApplicationFilters) (*entities.JobApplicationPage, error)
	DecideApplication(ctx context.Context, token string, applicationID uint64, decision entities.JobApplicationDecision) (*entities.JobApplication, error)
}
