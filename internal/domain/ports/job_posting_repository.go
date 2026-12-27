package ports

import (
	"context"
	"time"

	"zedlancer/backend/internal/domain/entities"
)

type JobPostingRepository interface {
	WalletBalance(ctx context.Context, employerID uint64, lock bool) (int64, error)
	TopUpWalletToPublicationFee(context.Context, uint64) (int64, error)
	DebitWallet(context.Context, uint64, int64) (int64, error)
	FindPublication(context.Context, uint64, string, string) (*entities.JobPostingPublication, error)
	RecordPublication(context.Context, uint64, string, string, *entities.JobPostingPublication) error
	PublicationTime(context.Context, string) (time.Time, error)
	ListPublished(context.Context, entities.OpportunityFilters) (*entities.OpportunityPage, error)
	ListPublishedForJobSeeker(context.Context, entities.OpportunityFilters, entities.OpportunityDashboard) (*entities.OpportunityPage, error)
	SaveForJobSeeker(context.Context, uint64, uint64) error
	UnsaveForJobSeeker(context.Context, uint64, uint64) error
	FindPublishedOpportunity(context.Context, uint64) (*entities.PublishedOpportunity, error)
	CreatePublished(context.Context, *entities.JobPosting, time.Time) error
	CreateDraft(context.Context, *entities.JobPosting) error
	PublishDraft(context.Context, uint64, uint64, time.Time) error
	FindPublicationForPosting(context.Context, uint64, uint64) (*entities.JobPostingPublication, error)
	ListOwned(context.Context, uint64, entities.EmployerPostingFilters) (*entities.EmployerPostingPage, error)
	FindOwned(context.Context, uint64, uint64, entities.JobPostingType, bool) (*entities.JobPosting, error)
	UpdateOwned(context.Context, *entities.JobPosting) error
	DeleteOwned(context.Context, uint64, uint64) ([]entities.JobPostingAttachment, error)
}
