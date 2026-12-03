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

func (s *EmployerJobPostingService) ListApplications(ctx context.Context, token string, filters entities.JobApplicationFilters) (*entities.JobApplicationPage, error) {
	employerID, _, err := s.authenticatedEmployer(ctx, token)
	if err != nil {
		return nil, err
	}
	switch filters.Status {
	case "", entities.JobApplicationPending, entities.JobApplicationNegotiating, entities.JobApplicationRejected, entities.JobApplicationClosed, entities.JobApplicationSelected:
	default:
		return nil, domainerrors.ErrInvalidJobApplication
	}
	if filters.Limit == 0 {
		filters.Limit = 20
	}
	if filters.Limit < 1 || filters.Limit > 100 || filters.Offset < 0 {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	return s.uow.Factory().JobApplicationRepository().ListOwned(ctx, employerID, filters)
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
