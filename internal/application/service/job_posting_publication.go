package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
)

func (s *EmployerJobPostingService) TopUpWalletForPublication(ctx context.Context, token string) (*entities.JobPostingPublicationQuote, error) {
	employerID, err := s.verifiedEmployerID(ctx, token)
	if err != nil {
		return nil, err
	}
	balance, err := s.uow.Factory().JobPostingRepository().TopUpWalletToPublicationFee(ctx, employerID)
	if err != nil {
		return nil, err
	}
	return publicationQuote(balance), nil
}

func (s *EmployerJobPostingService) QuotePublication(ctx context.Context, token string) (*entities.JobPostingPublicationQuote, error) {
	employerID, err := s.verifiedEmployerID(ctx, token)
	if err != nil {
		return nil, err
	}
	balance, err := s.uow.Factory().JobPostingRepository().WalletBalance(ctx, employerID, false)
	if err != nil {
		return nil, err
	}
	return publicationQuote(balance), nil
}

func publicationQuote(balance int64) *entities.JobPostingPublicationQuote {
	quote := &entities.JobPostingPublicationQuote{
		FeeToman: entities.JobPostingPublicationFeeToman, WalletBalanceToman: balance,
		CanPay:         balance >= entities.JobPostingPublicationFeeToman,
		ShortfallToman: max(entities.JobPostingPublicationFeeToman-balance, 0),
	}
	if quote.CanPay {
		remaining := balance - quote.FeeToman
		quote.BalanceAfterToman = &remaining
	}
	return quote
}

func (s *EmployerJobPostingService) Create(ctx context.Context, token, key string, in usecase.SaveJobPosting, files []ports.UploadFile) (*entities.JobPostingPublication, error) {
	in.Details = normalizedPostingDetails(in.Details)
	if err := validateJobPosting(in); err != nil {
		return nil, err
	}
	if key == "" && in.Details.Internship != nil && in.Details.Internship.UsesDeliveryPlan() {
		return nil, domainerrors.ErrInvalidPublicationKey
	}
	if len(key) > 128 || strings.IndexFunc(key, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		return nil, domainerrors.ErrInvalidPublicationKey
	}
	employerID, err := s.verifiedEmployerID(ctx, token)
	if err != nil {
		return nil, err
	}
	if len(files) != 0 && in.Details.OpportunityType != entities.WorkPosting {
		return nil, domainerrors.ErrInvalidUpload
	}
	validated, err := s.validatePostingAttachments(files)
	if err != nil {
		return nil, err
	}
	details, err := json.Marshal(in.Details)
	if err != nil {
		return nil, err
	}
	posting := &entities.JobPosting{
		EmployerID: employerID, Title: strings.TrimSpace(in.Title), Description: jobPostingDescription(in), Details: details,
	}
	var requestHash string
	if key != "" {
		requestHash, err = publicationRequestHash(posting, validated)
		if err != nil {
			return nil, err
		}
	}

	var receipt *entities.JobPostingPublication
	var uploaded []string
	err = s.uow.WithTransaction(func(factory ports.RepositoryFactory) error {
		repo := factory.JobPostingRepository()
		var balance int64
		if key != "" {
			// The wallet lock serializes same-employer requests before looking up the receipt.
			balance, err = repo.WalletBalance(ctx, employerID, true)
			if err != nil {
				return err
			}
			receipt, err = repo.FindPublication(ctx, employerID, key, requestHash)
			if err != nil || receipt != nil {
				return err
			}
		}
		publishedAt, err := repo.PublicationTime(ctx, in.Details.ApplyDeadline)
		if err != nil {
			return err
		}
		if key != "" && balance < entities.JobPostingPublicationFeeToman {
			return domainerrors.ErrInsufficientWalletBalance
		}
		balance, err = repo.DebitWallet(ctx, employerID, entities.JobPostingPublicationFeeToman)
		if err != nil {
			return err
		}
		posting.Attachments, uploaded, err = s.uploadPostingAttachments(ctx, validated)
		if err != nil {
			return err
		}
		if err := repo.CreatePublished(ctx, posting, publishedAt); err != nil {
			return err
		}
		receipt = &entities.JobPostingPublication{
			ID: posting.ID, Status: posting.Status, FeeToman: entities.JobPostingPublicationFeeToman,
			BalanceAfterToman: balance, PublishedAt: publishedAt,
		}
		return repo.RecordPublication(ctx, employerID, key, requestHash, receipt)
	})
	if err != nil {
		cleanupEmployerUploads(ctx, s.storage, uploaded)
		return nil, err
	}
	return receipt, nil
}

func publicationRequestHash(posting *entities.JobPosting, files []*ports.ValidatedFile) (string, error) {
	type attachment struct {
		Name   string
		SHA256 string
	}
	payload := struct {
		Title       string
		Description string
		Details     json.RawMessage
		Attachments []attachment
	}{Title: posting.Title, Description: posting.Description, Details: posting.Details}
	for _, file := range files {
		digest := sha256.New()
		if _, err := io.Copy(digest, file.Body); err != nil {
			return "", domainerrors.ErrInvalidUpload
		}
		if _, err := file.Body.Seek(0, io.SeekStart); err != nil {
			return "", domainerrors.ErrInvalidUpload
		}
		payload.Attachments = append(payload.Attachments, attachment{
			Name: filepath.Base(file.Name), SHA256: hex.EncodeToString(digest.Sum(nil)),
		})
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}
