package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
)

type WorkAgreementService struct {
	uow         ports.UnitOfWork
	individual  usecase.IndividualEmployerService
	legal       usecase.LegalEmployerService
	seeker      usecase.JobSeekerAuthService
	parent      usecase.ParentAccountService
	admin       usecase.AdminService
	gateway     ports.WorkPaymentGateway
	storage     ports.Storage
	attachments ports.AgreementMediaValidator
}

func NewWorkAgreementService(uow ports.UnitOfWork, individual usecase.IndividualEmployerService, legal usecase.LegalEmployerService, seeker usecase.JobSeekerAuthService, parent usecase.ParentAccountService, admin usecase.AdminService, gateway ports.WorkPaymentGateway, storage ports.Storage, attachments ports.AgreementMediaValidator) *WorkAgreementService {
	return &WorkAgreementService{uow: uow, individual: individual, legal: legal, seeker: seeker, parent: parent, admin: admin, gateway: gateway, storage: storage, attachments: attachments}
}

func (s *WorkAgreementService) repository() ports.WorkAgreementRepository {
	return s.uow.Factory().WorkAgreementRepository()
}

func (s *WorkAgreementService) actor(ctx context.Context, token string, role enums.AccountRole) (entities.AgreementActor, error) {
	actor := entities.AgreementActor{Role: role}
	switch role {
	case enums.RoleJobSeeker:
		seeker, err := s.seeker.Authenticate(ctx, token)
		if err != nil {
			return actor, err
		}
		actor.ID = seeker.ID
	case enums.RoleParent:
		parent, err := s.parent.Authenticate(ctx, token)
		if err != nil {
			return actor, err
		}
		actor.ID = parent.ID
	case enums.RoleAdmin:
		username, err := s.admin.Authenticate(ctx, token)
		actor.Username = username
		return actor, err
	case enums.RoleIndividualEmployer:
		employer, err := s.individual.Authenticate(ctx, token)
		if err == nil && employer != nil {
			actor.ID = employer.Employer.ID
			return actor, nil
		}
		if err != nil && !errors.Is(err, domainerrors.ErrUnauthenticated) {
			return actor, err
		}
		return s.actor(ctx, token, enums.RoleLegalEmployer)
	case enums.RoleLegalEmployer:
		employer, err := s.legal.Authenticate(ctx, token)
		if err != nil {
			return actor, err
		}
		if employer == nil {
			return actor, domainerrors.ErrUnauthenticated
		}
		actor.ID = employer.Employer.ID
	default:
		return actor, domainerrors.ErrUnauthenticated
	}
	return actor, nil
}

func (s *WorkAgreementService) JobSeekerCollaborations(ctx context.Context, token string, filters entities.JobSeekerCollaborationFilters) (*entities.JobSeekerCollaborationPage, error) {
	actor, err := s.actor(ctx, token, enums.RoleJobSeeker)
	if err != nil {
		return nil, err
	}
	switch filters.Tab {
	case "", entities.CollaborationTabAll, entities.CollaborationTabActive, entities.CollaborationTabCompleted, entities.CollaborationTabCancelled:
	default:
		return nil, domainerrors.ErrInvalidJobApplication
	}
	if filters.Limit == 0 {
		filters.Limit = 20
	}
	if filters.Limit < 1 || filters.Limit > 100 || filters.Offset < 0 {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	return s.repository().JobSeekerCollaborations(ctx, actor.ID, filters)
}

func (s *WorkAgreementService) contractActor(ctx context.Context, token string) (entities.AgreementActor, error) {
	return s.actorForRoles(ctx, token, enums.RoleJobSeeker, enums.RoleParent, enums.RoleIndividualEmployer, enums.RoleAdmin)
}

func (s *WorkAgreementService) actorForRoles(ctx context.Context, token string, roles ...enums.AccountRole) (entities.AgreementActor, error) {
	for _, role := range roles {
		actor, err := s.actor(ctx, token, role)
		if errors.Is(err, domainerrors.ErrUnauthenticated) {
			continue
		}
		if err != nil {
			return entities.AgreementActor{}, err
		}
		return actor, nil
	}
	return entities.AgreementActor{}, domainerrors.ErrUnauthenticated
}

func (s *WorkAgreementService) Read(ctx context.Context, token string, id uint64) (*entities.WorkAgreement, error) {
	actor, err := s.contractActor(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.repository().Agreement(ctx, actor, id)
}

func (s *WorkAgreementService) Workflow(ctx context.Context, token string, id uint64) (*entities.AgreementWorkflow, error) {
	actor, err := s.contractActor(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.repository().Workflow(ctx, actor, id)
}

func (s *WorkAgreementService) PaymentSchedule(ctx context.Context, token string, id uint64) (*entities.AgreementPaymentSchedule, error) {
	actor, err := s.contractActor(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.repository().PaymentSchedule(ctx, actor, id)
}

func (s *WorkAgreementService) ApplyWorkflow(ctx context.Context, token string, id uint64, op entities.AgreementOperation, command entities.AgreementCommand) (any, error) {
	actor, err := s.contractActor(ctx, token)
	if err != nil {
		return nil, err
	}
	if op == entities.ReviseInternshipAgreement {
		revision := command.InternshipRevision
		if revision.Details == nil || revision.Details.Internship == nil || !revision.Details.Internship.UsesDeliveryPlan() {
			return nil, domainerrors.ErrInvalidJobPosting
		}
		revision.Details.OpportunityType = entities.InternshipPosting
		input := usecase.SaveJobPosting{Title: revision.Title, Description: revision.Description, Details: revision.Details}
		if err := validateJobPosting(input); err != nil {
			return nil, err
		}
		revision.Title, revision.Description = strings.TrimSpace(input.Title), jobPostingDescription(input)
	}
	return s.repository().ApplyWorkflow(ctx, actor, id, op, command)
}

func (s *WorkAgreementService) List(ctx context.Context, token string, role enums.AccountRole, status entities.WorkAgreementStatus, limit, offset int, scope entities.AgreementListScope) ([]entities.WorkAgreement, error) {
	actor, err := s.actor(ctx, token, role)
	if err != nil {
		return nil, err
	}
	switch status {
	case "", entities.AwaitingWorkTerms, entities.AwaitingWorkTermsApproval, entities.AwaitingWorkPlan,
		entities.AwaitingWorkPlanReview, entities.AwaitingWorkFinalApproval, entities.AwaitingWorkFunding, entities.AwaitingSeekerApproval, entities.AwaitingParentApproval, entities.AwaitingInternshipRevisions, entities.AwaitingInternshipSignatures, entities.AwaitingEmployerPayment, entities.AgreementScheduled,
		entities.AgreementInProgress, entities.AgreementSeekerRejected, entities.AgreementParentRejected, entities.AgreementCancelled, entities.AgreementExpired, entities.AgreementCompleted, entities.AgreementEndedCancelled, entities.AgreementSeekerCancelled:
	default:
		return nil, domainerrors.ErrInvalidJobApplication
	}
	return s.repository().Agreements(ctx, actor, status, limit, offset, scope)
}

func (s *WorkAgreementService) Decide(ctx context.Context, token string, role enums.AccountRole, id uint64, decision entities.JobApplicationDecision, reason string, versionID uint64) (*entities.WorkAgreement, error) {
	actor, err := s.actor(ctx, token, role)
	if err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	if (decision != entities.ApproveJobApplication && decision != entities.RejectJobApplication) ||
		utf8.RuneCountInString(reason) > 1000 || strings.ContainsRune(reason, 0) || (reason != "" && decision == entities.ApproveJobApplication) {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	return s.repository().TransitionAgreement(ctx, actor, id, decision, reason, versionID)
}

var workPaymentKey = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
var workPaymentID = regexp.MustCompile(`^[A-Z2-7]{26}$`)

func (s *WorkAgreementService) Pay(ctx context.Context, token string, id uint64, key string) (*entities.WorkPayment, error) {
	return s.pay(ctx, token, id, 0, 0, key)
}

func (s *WorkAgreementService) PayInstallment(ctx context.Context, token string, id, installmentID uint64, key string) (*entities.WorkPayment, error) {
	return s.pay(ctx, token, id, installmentID, 0, key)
}

func (s *WorkAgreementService) PayChange(ctx context.Context, token string, id, changeID uint64, key string) (*entities.WorkPayment, error) {
	return s.pay(ctx, token, id, 0, changeID, key)
}

func (s *WorkAgreementService) pay(ctx context.Context, token string, id, installmentID, changeID uint64, key string) (*entities.WorkPayment, error) {
	actor, err := s.actor(ctx, token, enums.RoleIndividualEmployer)
	if err != nil {
		return nil, err
	}
	if !workPaymentKey.MatchString(key) {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	repo := s.repository()
	if s.gateway.SimulationEnabled() {
		return repo.SimulatePayment(ctx, actor.ID, id, installmentID, changeID)
	}
	payment, err := repo.ReservePayment(ctx, actor.ID, id, installmentID, changeID, key)
	if err != nil {
		return nil, err
	}
	if payment.Status != entities.PaymentPending {
		payment.PaymentURL = ""
		return payment, nil
	}
	if !time.Now().Before(payment.ExpiresAt) {
		confirmed, err := s.Confirm(ctx, payment.ID)
		if confirmed != nil {
			confirmed.PaymentURL = ""
		}
		return confirmed, err
	}
	if payment.PaymentURL != "" {
		return payment, nil
	}
	url, err := s.gateway.Create(ctx, payment.ID, payment.AmountToman, payment.ExpiresAt)
	if err != nil {
		return nil, domainerrors.ErrWorkPaymentUnavailable
	}
	return repo.SavePaymentURL(ctx, payment.ID, url)
}

func (s *WorkAgreementService) Confirm(ctx context.Context, id string) (*entities.WorkPayment, error) {
	if !workPaymentID.MatchString(id) {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	repo := s.repository()
	exists, err := repo.PaymentExists(ctx, id)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, domainerrors.ErrAgreementNotFound
	}
	verified, err := s.gateway.Verify(ctx, id)
	if err != nil {
		return nil, domainerrors.ErrWorkPaymentUnavailable
	}
	switch verified.Status {
	case "paid":
		if strings.TrimSpace(verified.Reference) == "" || len(verified.Reference) > 255 || strings.ContainsRune(verified.Reference, 0) ||
			verified.AmountToman <= 0 || verified.PaidAt.IsZero() {
			return nil, domainerrors.ErrWorkPaymentUnavailable
		}
	case "pending", "failed":
	default:
		return nil, domainerrors.ErrWorkPaymentUnavailable
	}
	return repo.ConfirmPayment(ctx, id, verified)
}
