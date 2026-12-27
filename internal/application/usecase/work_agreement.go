package usecase

import (
	"context"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/ports"
)

type WorkAgreementService interface {
	InternshipCertificate(context.Context, string, uint64) (*entities.InternshipCertificate, error)
	VerifyInternshipCertificate(context.Context, string) (*entities.InternshipCertificateVerification, error)
	ReadInternshipLearning(context.Context, string, enums.AccountRole, uint64) (*entities.InternshipLearning, error)
	SaveInternshipLearning(context.Context, string, uint64, entities.InternshipLearningInput) (*entities.InternshipLearning, error)
	UploadInternshipResource(context.Context, string, uint64, string, string, ports.UploadFile) (*entities.InternshipResource, error)
	InternshipResourceURL(context.Context, string, enums.AccountRole, uint64, uint64) (string, error)
	DeleteInternshipResource(context.Context, string, uint64, uint64) error
	ReadInternshipLesson(context.Context, string, uint64, string) (*entities.InternshipLesson, error)
	InternshipEnrollments(context.Context, string, enums.AccountRole, uint64, int, int) (*entities.InternshipEnrollmentPage, error)
	WorkChatActor(context.Context, string, enums.AccountRole) (entities.AgreementActor, error)
	WorkChatMessages(context.Context, entities.AgreementActor, uint64, entities.WorkChatQuery) (*entities.WorkChatPage, error)
	SendWorkChatMessage(context.Context, entities.AgreementActor, uint64, string, string) (*entities.WorkChatMessage, error)

	ReadWork(context.Context, string, enums.AccountRole, uint64) (*entities.WorkAgreement, error)
	ApplyWorkAction(context.Context, string, enums.AccountRole, uint64, entities.WorkAction, entities.WorkActionInput) (*entities.WorkAgreement, error)
	SubmitWorkVersion(context.Context, string, uint64, int, int, []ports.UploadFile) (*entities.WorkAgreement, error)
	WorkSubmissionAttachmentURL(context.Context, string, enums.AccountRole, uint64, int, int, uint64) (string, error)

	SubmitDelivery(context.Context, string, uint64, entities.AgreementOperation, entities.AgreementDeliveryInput, []ports.UploadFile) (*entities.AgreementDelivery, error)
	AgreementAttachmentURL(context.Context, string, uint64, uint64, uint64) (string, error)

	Workflow(context.Context, string, uint64) (*entities.AgreementWorkflow, error)
	PaymentSchedule(context.Context, string, uint64) (*entities.AgreementPaymentSchedule, error)
	PayChange(context.Context, string, uint64, uint64, string) (*entities.WorkPayment, error)
	ApplyWorkflow(context.Context, string, uint64, entities.AgreementOperation, entities.AgreementCommand) (any, error)
	PayInstallment(context.Context, string, uint64, uint64, string) (*entities.WorkPayment, error)

	JobSeekerCollaborations(context.Context, string, entities.JobSeekerCollaborationFilters) (*entities.JobSeekerCollaborationPage, error)
	Read(context.Context, string, uint64) (*entities.WorkAgreement, error)
	List(context.Context, string, enums.AccountRole, entities.WorkAgreementStatus, int, int, entities.AgreementListScope) ([]entities.WorkAgreement, error)
	Decide(context.Context, string, enums.AccountRole, uint64, entities.JobApplicationDecision, string, uint64) (*entities.WorkAgreement, error)
	Pay(context.Context, string, uint64, string) (*entities.WorkPayment, error)
	Confirm(context.Context, string) (*entities.WorkPayment, error)
}
