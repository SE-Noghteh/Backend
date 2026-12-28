package service

import (
	"context"
	"encoding/json"
	"strings"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/ports"
)

func (s *EmployerJobPostingService) CreateWorkDraft(ctx context.Context, token string, in usecase.SaveJobPosting, files []ports.UploadFile) (*entities.JobPosting, error) {
	in.Details = normalizedPostingDetails(in.Details)
	if err := validatePosting(in, postingValidationOptions{requireWorkPlan: true, requireWorkCatalogSkills: true}); err != nil {
		return nil, err
	}
	employerID, err := s.verifiedEmployerID(ctx, token)
	if err != nil {
		return nil, err
	}
	validated, err := s.validatePostingAttachments(files)
	if err != nil {
		return nil, err
	}
	details, err := json.Marshal(in.Details)
	if err != nil {
		return nil, err
	}
	attachments, uploaded, err := s.uploadPostingAttachments(ctx, validated)
	if err != nil {
		cleanupEmployerUploads(ctx, s.storage, uploaded)
		return nil, err
	}
	posting := &entities.JobPosting{
		EmployerID: employerID, Title: strings.TrimSpace(in.Title), Description: jobPostingDescription(in),
		Details: details, Attachments: attachments,
	}
	if err := s.uow.Factory().JobPostingRepository().CreateDraft(ctx, posting); err != nil {
		cleanupEmployerUploads(ctx, s.storage, uploaded)
		return nil, err
	}
	return posting, nil
}

func (s *EmployerJobPostingService) PublishWorkDraft(ctx context.Context, token string, id uint64) (*entities.JobPostingPublication, error) {
	employerID, err := s.verifiedEmployerID(ctx, token)
	if err != nil {
		return nil, err
	}
	var receipt *entities.JobPostingPublication
	err = s.uow.WithTransaction(func(factory ports.RepositoryFactory) error {
		repo := factory.JobPostingRepository()
		posting, err := repo.FindOwned(ctx, id, employerID, entities.WorkPosting, true)
		if err != nil {
			return err
		}
		// The draft lock serializes publication by posting ID, including retries.
		if posting.Status != "draft" {
			receipt, err = repo.FindPublicationForPosting(ctx, employerID, id)
			return err
		}
		var details entities.JobPostingDetails
		if err := json.Unmarshal(posting.Details, &details); err != nil {
			return err
		}
		if err := validateJobPosting(usecase.SaveJobPosting{Title: posting.Title, Description: posting.Description, Details: &details}); err != nil {
			return err
		}
		publishedAt, err := repo.PublicationTime(ctx, details.ApplyDeadline)
		if err != nil {
			return err
		}
		balance, err := repo.DebitWallet(ctx, employerID, entities.JobPostingPublicationFeeToman)
		if err != nil {
			return err
		}
		if err := repo.PublishDraft(ctx, id, employerID, publishedAt); err != nil {
			return err
		}
		receipt = &entities.JobPostingPublication{
			ID: id, Status: "published", FeeToman: entities.JobPostingPublicationFeeToman,
			BalanceAfterToman: balance, PublishedAt: publishedAt,
		}
		return repo.RecordPublication(ctx, employerID, posting.Title, "", "", receipt)
	})
	if err != nil {
		return nil, err
	}
	return receipt, nil
}
