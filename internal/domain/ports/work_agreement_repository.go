package ports

import (
	"context"

	"zedlancer/backend/internal/domain/entities"
)

type WorkAgreementRepository interface {
	JobSeekerCollaborations(context.Context, uint64, entities.JobSeekerCollaborationFilters) (*entities.JobSeekerCollaborationPage, error)
	Agreement(context.Context, entities.AgreementActor, uint64) (*entities.WorkAgreement, error)
	Agreements(context.Context, entities.AgreementActor, entities.WorkAgreementStatus, int, int) ([]entities.WorkAgreement, error)
	TransitionAgreement(context.Context, entities.AgreementActor, uint64, entities.JobApplicationDecision, string) (*entities.WorkAgreement, error)
	SimulatePayment(context.Context, uint64, uint64) (*entities.WorkPayment, error)
	ReservePayment(context.Context, uint64, uint64, string) (*entities.WorkPayment, error)
	SavePaymentURL(context.Context, string, string) (*entities.WorkPayment, error)
	PaymentExists(context.Context, string) (bool, error)
	ConfirmPayment(context.Context, string, VerifiedWorkPayment) (*entities.WorkPayment, error)
}
