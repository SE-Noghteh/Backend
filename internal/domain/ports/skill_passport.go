package ports

import (
	"context"
	"time"

	"zedlancer/backend/internal/domain/entities"
)

type SkillPassportRepository interface {
	AboutMe(context.Context, uint64) (string, error)
	UpdateAboutMe(context.Context, uint64, string) error
	SkillEvidence(context.Context, uint64) ([]entities.PassportSkillEvidence, error)
	ActivityAgreements(context.Context, uint64, time.Time) ([]entities.WorkAgreement, error)
	Collaborations(context.Context, uint64, int, int) (*entities.PassportCollaborationPage, error)
	EmployerReviews(context.Context, uint64, int, int) (*entities.PassportEmployerReviewPage, error)
	Projects(context.Context, uint64, int, int) ([]entities.PassportProject, error)
	Project(context.Context, uint64, uint64) (*entities.PassportProjectSource, error)
	CreatePortfolio(context.Context, *entities.PassportPortfolioRecord) error
	ListRelatedPortfolio(context.Context, uint64, []string, int) ([]entities.PassportPortfolioRecord, int64, error)
	ListPortfolio(context.Context, uint64, int, int) ([]entities.PassportPortfolioRecord, int64, int64, error)
	Portfolio(context.Context, uint64, uint64) (*entities.PassportPortfolioRecord, error)
	UpdatePortfolio(context.Context, entities.PassportPortfolioRecord) (string, error)
	DeletePortfolio(context.Context, uint64, uint64) (string, error)
}
