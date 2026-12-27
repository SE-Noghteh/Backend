package postgres

import (
	"encoding/json"
	"strings"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func mergeAgreementTerms(current, proposal entities.AgreementTerms) entities.AgreementTerms {
	if proposal.AmountToman != nil {
		current.AmountToman = proposal.AmountToman
	}
	if proposal.AgreedHours != nil {
		current.AgreedHours = proposal.AgreedHours
	}
	if proposal.StartDate != "" {
		current.StartDate = proposal.StartDate
	}
	if proposal.DeliveryDeadline != "" {
		current.DeliveryDeadline = proposal.DeliveryDeadline
	}
	if proposal.Description != nil {
		current.Description = proposal.Description
	}
	if proposal.Deliverables != nil {
		current.Deliverables = proposal.Deliverables
	}
	if proposal.DurationMonths != 0 {
		current.DurationMonths = proposal.DurationMonths
	}
	if proposal.PaymentMode != "" {
		current.PaymentMode = proposal.PaymentMode
	}
	return current
}

func validateAgreementTerms(row *models.WorkAgreementRow, current, proposed entities.AgreementTerms, tx *gorm.DB) (entities.AgreementTerms, error) {
	terms := mergeAgreementTerms(current, proposed)
	if terms.AgreedHours != nil && (*terms.AgreedHours < 1 || *terms.AgreedHours > 100000) {
		return terms, domainerrors.ErrInvalidJobApplication
	}
	if proposed.Description != nil {
		description := strings.TrimSpace(*proposed.Description)
		if description == "" {
			return terms, domainerrors.ErrInvalidJobApplication
		}
		terms.Description = &description
	}
	start, err := agreementDate(terms.StartDate)
	if err != nil {
		return terms, domainerrors.ErrInvalidJobApplication
	}
	if proposed.StartDate != "" && proposed.StartDate != current.StartDate {
		today := tx.NowFunc().In(agreementTimeZone).Format("2006-01-02")
		if proposed.StartDate < today || agreementInWork(row, tx.NowFunc()) {
			return terms, domainerrors.ErrAgreementConflict
		}
	}
	if row.OpportunityType == entities.InternshipPosting {
		if terms.DurationMonths < 1 || terms.DurationMonths > 24 ||
			(terms.PaymentMode == entities.InternshipUnpaid) != (*terms.AmountToman == 0) {
			return terms, domainerrors.ErrInvalidJobApplication
		}
		end := agreementMonth(start, terms.DurationMonths).Format("2006-01-02")
		if proposed.DeliveryDeadline != "" && proposed.DeliveryDeadline != end {
			return terms, domainerrors.ErrInvalidJobApplication
		}
		terms.DeliveryDeadline = end
		if terms.PaymentMode != entities.InternshipUnpaid && *terms.AmountToman < int64(terms.DurationMonths) {
			return terms, domainerrors.ErrInvalidJobApplication
		}
		changesPlan := terms.DurationMonths != current.DurationMonths || terms.PaymentMode != current.PaymentMode ||
			*terms.AmountToman != *current.AmountToman
		if changesPlan && (row.Status == entities.AgreementScheduled || agreementInWork(row, tx.NowFunc())) {
			return terms, domainerrors.ErrAgreementConflict
		}
	} else {
		end, err := agreementDate(terms.DeliveryDeadline)
		if err != nil || end.Before(start) || *terms.AmountToman <= 0 || proposed.PaymentMode != "" || proposed.DurationMonths != 0 {
			return terms, domainerrors.ErrInvalidJobApplication
		}
	}
	return terms, nil
}

func proposeAgreementChange(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.AgreementChangeInput) (*entities.AgreementChangeRequest, error) {
	if !agreementParty(actor) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	if !row.Active || row.Entity().At(tx.NowFunc()).Status == entities.AgreementExpired || openAgreementDispute(flow) ||
		flow.Settlement != nil || awaitingDeliveryDecision(flow) || input.VersionID != row.ActiveVersionID {
		return nil, domainerrors.ErrAgreementConflict
	}
	current := flow.Versions[len(flow.Versions)-1].Terms
	terms, err := validateAgreementTerms(row, current, input.Terms, tx)
	if err != nil {
		return nil, err
	}
	oldJSON, err := json.Marshal(current)
	if err != nil {
		return nil, err
	}
	newJSON, err := json.Marshal(terms)
	if err != nil {
		return nil, err
	}
	if string(oldJSON) == string(newJSON) {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	now := tx.NowFunc()
	if len(flow.Changes) > 0 {
		previous := &flow.Changes[len(flow.Changes)-1]
		switch previous.Status {
		case "pending", "awaiting_parent":
			previous.Status, previous.DecidedAt = "superseded", &now
		case "awaiting_funding", "awaiting_refund":
			return nil, domainerrors.ErrAgreementConflict
		}
	}
	flow.Changes = append(flow.Changes, entities.AgreementChangeRequest{
		ID: uint64(len(flow.Changes) + 1), VersionID: row.ActiveVersionID, ProposedBy: actor.Role, ProposerID: actor.ID,
		PreviousTerms: current, Terms: terms, Reason: strings.TrimSpace(input.Reason), Status: "pending", CreatedAt: now,
	})
	return &flow.Changes[len(flow.Changes)-1], nil
}

func decideAgreementChange(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, id uint64, decision entities.AgreementDecisionInput) (*entities.AgreementChangeRequest, error) {
	if id == 0 || id > uint64(len(flow.Changes)) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	change := &flow.Changes[id-1]
	if !row.Active || openAgreementDispute(flow) || flow.Settlement != nil || awaitingDeliveryDecision(flow) ||
		row.Entity().At(tx.NowFunc()).Status == entities.AgreementExpired || change.VersionID != row.ActiveVersionID {
		return nil, domainerrors.ErrAgreementConflict
	}
	if actor.Role == enums.RoleParent {
		if change.Status != "awaiting_parent" {
			return nil, domainerrors.ErrAgreementConflict
		}
	} else {
		if !agreementParty(actor) || sameAgreementParty(actor.Role, change.ProposedBy) {
			return nil, domainerrors.ErrAgreementNotFound
		}
		if change.Status != "pending" {
			return nil, domainerrors.ErrAgreementConflict
		}
	}
	now := tx.NowFunc()
	change.DecidedAt = &now
	change.Decisions = append(change.Decisions, entities.AgreementApproval{
		Role: actor.Role, ActorID: actor.ID, Decision: decision.Decision, Reason: strings.TrimSpace(decision.Comment), CreatedAt: now,
	})
	switch decision.Decision {
	case "reject":
		change.Status = "rejected"
	case "approve":
		if actor.Role != enums.RoleParent && row.RequiresParentApproval {
			change.Status = "awaiting_parent"
			return change, nil
		}
		if _, err := validateAgreementTerms(row, change.PreviousTerms, change.Terms, tx); err != nil {
			return nil, err
		}
		if row.OpportunityType == entities.WorkPosting && row.FundedAt != nil && *change.Terms.AmountToman != row.AmountToman {
			change.Status = "awaiting_funding"
			if *change.Terms.AmountToman < row.AmountToman {
				change.Status = "awaiting_refund"
			}
			return change, nil
		}
		if actor.Role == enums.RoleParent {
			row.ParentID = &actor.ID
		}
		if err := activateAgreementChange(tx, row, flow, change); err != nil {
			return nil, err
		}
	default:
		return nil, domainerrors.ErrInvalidJobApplication
	}
	return change, nil
}

func activateAgreementChange(tx *gorm.DB, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, change *entities.AgreementChangeRequest) error {
	var pending int64
	if err := tx.Model(&models.WorkPaymentRow{}).Where("work_agreement_id = ? AND status IN ?", row.ID,
		[]entities.WorkPaymentStatus{entities.PaymentPending, entities.PaymentReconciliation}).Count(&pending).Error; err != nil {
		return err
	}
	if pending != 0 {
		return domainerrors.ErrAgreementConflict
	}
	var details entities.JobPostingDetails
	if err := json.Unmarshal(row.Terms, &details); err != nil {
		return err
	}
	terms := change.Terms
	start, err := agreementDate(terms.StartDate)
	if err != nil {
		return err
	}
	oldStart := row.StartsAt
	if terms.StartDate == change.PreviousTerms.StartDate {
		start = row.StartsAt
	}
	row.StartsAt, row.AmountToman, row.Description = start, *terms.AmountToman, *terms.Description
	if terms.Deliverables != nil {
		details.Deliverables = *terms.Deliverables
	}
	if row.OpportunityType == entities.InternshipPosting {
		details.Internship.StartDate, details.Internship.DurationMonths = terms.StartDate, terms.DurationMonths
		details.Internship.PaymentMode = terms.PaymentMode
		details.Internship.HasMonthlyStipend = terms.PaymentMode != entities.InternshipUnpaid
		details.Internship.MonthlyStipendToman = row.AmountToman / int64(terms.DurationMonths)
		row.PaymentMode = terms.PaymentMode
		end := agreementMonth(start, terms.DurationMonths)
		row.EndsAt = &end
		if row.Status == entities.AgreementScheduled && !oldStart.Equal(start) {
			if err := rescheduleInternship(tx, row); err != nil {
				return err
			}
		}
	} else {
		details.StartDate, details.BudgetToman, details.DeliveryDeadline = terms.StartDate, row.AmountToman, terms.DeliveryDeadline
	}
	details.AgreedHours = terms.AgreedHours
	row.Terms, err = json.Marshal(details)
	if err != nil {
		return err
	}
	now := tx.NowFunc()
	initial := row.Status == entities.AwaitingEmployerPayment || row.Status == entities.AwaitingParentApproval || row.Status == entities.AwaitingSeekerApproval
	if initial {
		if !now.Before(row.Entity().ActivationCutoff()) && row.PaymentMode != entities.InternshipUnpaid && row.PaymentMode != entities.InternshipEnd {
			return domainerrors.ErrAgreementConflict
		}
		if err := tx.Where("contract_id = ?", row.ID).Delete(&models.AgreementInstallmentRow{}).Error; err != nil {
			return err
		}
	}
	row.ActiveVersionID++
	flow.Versions = append(flow.Versions, entities.AgreementVersion{
		ID: row.ActiveVersionID, Terms: terms, CreatedAt: now,
		Approvals: append([]entities.AgreementApproval{{
			Role: change.ProposedBy, ActorID: change.ProposerID, Decision: "approve", CreatedAt: change.CreatedAt,
		}}, change.Decisions...),
	})
	change.Status = "approved"
	if initial {
		return setupApprovedAgreement(tx, row, now)
	}
	return tx.Save(row).Error
}
