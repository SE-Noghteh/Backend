package postgres

import (
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func internshipAgreementVersion(flow *entities.AgreementWorkflow) *entities.AgreementVersion {
	if len(flow.Versions) == 0 {
		return nil
	}
	version := &flow.Versions[len(flow.Versions)-1]
	if version.Internship == nil || version.Internship.Internship == nil {
		return nil
	}
	return version
}

func internshipEnrolled(row *models.WorkAgreementRow, flow *entities.AgreementWorkflow) bool {
	if version := internshipAgreementVersion(flow); version != nil {
		return version.SignedAt != nil
	}
	return row.Status == entities.AgreementScheduled || row.Status == entities.AgreementInProgress || row.Status == entities.AgreementCompleted
}

func internshipPartySigned(flow *entities.AgreementWorkflow, role enums.AccountRole) bool {
	version := internshipAgreementVersion(flow)
	for _, approval := range version.Approvals {
		if sameAgreementParty(approval.Role, role) && approval.Decision == "sign" {
			return true
		}
	}
	return false
}

func signInternshipAgreement(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.InternshipSignatureInput) (*entities.WorkAgreement, error) {
	version := internshipAgreementVersion(flow)
	if version == nil || !agreementParty(actor) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	if input.VersionID != version.ID {
		return nil, domainerrors.ErrAgreementConflict
	}
	view := func(now time.Time) *entities.WorkAgreement {
		result := row.Entity().At(now)
		result.Workflow = flow
		result.AllowedActions = allowedAgreementActions(actor, row, flow, now)
		return &result
	}
	now := tx.NowFunc()
	if internshipPartySigned(flow, actor.Role) {
		return view(now), nil
	}
	if row.Status != entities.AwaitingInternshipSignatures || !now.Before(row.Entity().ActivationCutoff()) {
		return nil, domainerrors.ErrAgreementConflict
	}
	version.Approvals = append(version.Approvals, entities.AgreementApproval{
		Role: actor.Role, ActorID: actor.ID, Decision: "sign", CreatedAt: now,
	})
	if internshipPartySigned(flow, enums.RoleJobSeeker) && internshipPartySigned(flow, enums.RoleIndividualEmployer) {
		version.SignedAt = &now
		if err := setupApprovedAgreement(tx, row, now); err != nil {
			return nil, err
		}
	}
	return view(now), nil
}
