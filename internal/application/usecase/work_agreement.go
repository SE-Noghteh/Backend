package usecase

import (
	"context"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
)

type WorkAgreementService interface {
	JobSeekerCollaborations(context.Context, string, entities.JobSeekerCollaborationFilters) (*entities.JobSeekerCollaborationPage, error)
	Read(context.Context, string, uint64) (*entities.WorkAgreement, error)
	List(context.Context, string, enums.AccountRole, entities.WorkAgreementStatus, int, int) ([]entities.WorkAgreement, error)
	Decide(context.Context, string, enums.AccountRole, uint64, entities.JobApplicationDecision, string) (*entities.WorkAgreement, error)
	Pay(context.Context, string, uint64, string) (*entities.WorkPayment, error)
	Confirm(context.Context, string) (*entities.WorkPayment, error)
}
