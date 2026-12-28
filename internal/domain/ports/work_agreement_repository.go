package ports

import (
	"context"

	"zedlancer/backend/internal/domain/entities"
)

type WorkAgreementRepository interface {
	InternshipCertificate(context.Context, entities.AgreementActor, uint64) (*entities.InternshipCertificate, error)
	VerifyInternshipCertificate(context.Context, string) (*entities.InternshipCertificateVerification, error)
	ReadInternshipLearning(context.Context, entities.AgreementActor, uint64) (*entities.InternshipLearning, error)
	SaveInternshipLearning(context.Context, entities.AgreementActor, uint64, entities.InternshipLearningInput) (*entities.InternshipLearning, []string, error)
	SaveInternshipResource(context.Context, entities.AgreementActor, uint64, string, entities.InternshipResource, string) (*entities.InternshipResource, error)
	FindInternshipResource(context.Context, entities.AgreementActor, uint64, uint64) (string, error)
	DeleteInternshipResource(context.Context, entities.AgreementActor, uint64, uint64) (string, error)
	ReadInternshipLesson(context.Context, entities.AgreementActor, uint64, string) (*entities.InternshipLesson, error)
	InternshipEnrollments(context.Context, entities.AgreementActor, uint64, int, int) (*entities.InternshipEnrollmentPage, error)
	WorkChatMessages(context.Context, entities.AgreementActor, uint64, entities.WorkChatQuery) (*entities.WorkChatPage, error)
	SaveWorkChatMessage(context.Context, entities.AgreementActor, uint64, string, string) (*entities.WorkChatMessage, error)

	ApplyWorkAction(context.Context, entities.AgreementActor, uint64, entities.WorkAction, entities.WorkActionInput) (*entities.WorkAgreement, error)
	WorkSubmissionAttachment(context.Context, entities.AgreementActor, uint64, int, int, uint64) (*entities.JobPostingAttachment, error)

	AgreementAttachment(context.Context, entities.AgreementActor, uint64, uint64, uint64) (*entities.JobPostingAttachment, error)
	Workflow(context.Context, entities.AgreementActor, uint64) (*entities.AgreementWorkflow, error)
	PaymentSchedule(context.Context, entities.AgreementActor, uint64) (*entities.AgreementPaymentSchedule, error)
	ApplyWorkflow(context.Context, entities.AgreementActor, uint64, entities.AgreementOperation, entities.AgreementCommand) (any, error)

	JobSeekerCollaborations(context.Context, uint64, entities.JobSeekerCollaborationFilters) (*entities.JobSeekerCollaborationPage, error)
	Agreement(context.Context, entities.AgreementActor, uint64) (*entities.WorkAgreement, error)
	Agreements(context.Context, entities.AgreementActor, entities.WorkAgreementStatus, int, int, entities.AgreementListScope) ([]entities.WorkAgreement, error)
	TransitionAgreement(context.Context, entities.AgreementActor, uint64, entities.JobApplicationDecision, string, uint64) (*entities.WorkAgreement, error)
	SimulatePayment(context.Context, uint64, uint64, uint64, uint64) (*entities.WorkPayment, error)
	ReservePayment(context.Context, uint64, uint64, uint64, uint64, string) (*entities.WorkPayment, error)
	SavePaymentURL(context.Context, string, string) (*entities.WorkPayment, error)
	PaymentExists(context.Context, string) (bool, error)
	ConfirmPayment(context.Context, string, VerifiedWorkPayment) (*entities.WorkPayment, error)
}
