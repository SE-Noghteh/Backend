package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
)

func (s *EmployerJobPostingService) SubmitApplication(ctx context.Context, seekerID, postingID uint64, message string) (*entities.JobApplication, error) {
	if utf8.RuneCountInString(message) > 2000 || strings.ContainsRune(message, 0) {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	return s.uow.Factory().JobApplicationRepository().Submit(ctx, seekerID, postingID, strings.TrimSpace(message))
}

func (s *EmployerJobPostingService) ListJobSeekerApplications(ctx context.Context, seekerID uint64, filters entities.JobSeekerJobApplicationFilters) (*entities.JobSeekerJobApplicationPage, error) {
	limit, err := jobApplicationPageLimit(filters.Status, filters.Limit, filters.Offset)
	if err != nil {
		return nil, err
	}
	filters.Limit = limit
	return s.uow.Factory().JobApplicationRepository().ListByJobSeeker(ctx, seekerID, filters)
}

func (s *EmployerJobPostingService) GetJobSeekerApplication(ctx context.Context, seekerID, applicationID uint64) (*entities.JobSeekerJobApplication, error) {
	return s.uow.Factory().JobApplicationRepository().GetByJobSeeker(ctx, seekerID, applicationID)
}

func (s *EmployerJobPostingService) ListApplications(ctx context.Context, token string, filters entities.JobApplicationFilters) (*entities.JobApplicationPage, error) {
	employerID, _, err := s.authenticatedEmployer(ctx, token)
	if err != nil {
		return nil, err
	}
	limit, err := jobApplicationPageLimit(filters.Status, filters.Limit, filters.Offset)
	if err != nil {
		return nil, err
	}
	filters.Limit = limit
	return s.uow.Factory().JobApplicationRepository().ListOwned(ctx, employerID, filters)
}

func jobApplicationPageLimit(status entities.JobApplicationStatus, limit, offset int) (int, error) {
	switch status {
	case "", entities.JobApplicationPending, entities.JobApplicationNegotiating, entities.JobApplicationRejected, entities.JobApplicationClosed, entities.JobApplicationSelected:
	default:
		return 0, domainerrors.ErrInvalidJobApplication
	}
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 100 || offset < 0 {
		return 0, domainerrors.ErrInvalidJobApplication
	}
	return limit, nil
}

func (s *EmployerJobPostingService) DecideApplication(ctx context.Context, token string, applicationID uint64, decision entities.JobApplicationDecision) (*entities.JobApplication, error) {
	employerID, _, err := s.authenticatedEmployer(ctx, token)
	if err != nil {
		return nil, err
	}
	var status entities.JobApplicationStatus
	switch decision {
	case entities.ApproveJobApplication:
		status = entities.JobApplicationNegotiating
	case entities.RejectJobApplication:
		status = entities.JobApplicationRejected
	default:
		return nil, domainerrors.ErrInvalidJobApplication
	}
	return s.uow.Factory().JobApplicationRepository().Decide(ctx, employerID, applicationID, status)
}
