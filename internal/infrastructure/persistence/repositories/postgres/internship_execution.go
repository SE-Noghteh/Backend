package postgres

import (
	"strings"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func effectiveInternshipDeadline(flow *entities.AgreementWorkflow, stage entities.InternshipStage) string {
	for i := len(flow.InternshipDeadlineRequests) - 1; i >= 0; i-- {
		item := flow.InternshipDeadlineRequests[i]
		if item.Status == "approved" && item.StageID == stage.ID {
			return item.ProposedDeadline
		}
	}
	return stage.Deadline
}

func pendingInternshipDeadline(flow *entities.AgreementWorkflow) *entities.InternshipDeadlineRequest {
	if last := len(flow.InternshipDeadlineRequests) - 1; last >= 0 && flow.InternshipDeadlineRequests[last].Status == "pending" {
		return &flow.InternshipDeadlineRequests[last]
	}
	return nil
}

func internshipDeadlineBounds(row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, stageID string) (string, string, error) {
	if row.EndsAt == nil {
		return "", "", domainerrors.ErrAgreementConflict
	}
	end := row.EndsAt.In(agreementTimeZone).Format(time.DateOnly)
	if stageID == "" {
		return end, "", nil
	}
	terms := internshipAgreementVersion(flow).Internship.Internship
	for i, stage := range terms.Stages {
		if stage.ID == stageID {
			if internshipStageApproved(flow, stageID) {
				return "", "", domainerrors.ErrAgreementConflict
			}
			if i+1 < len(terms.Stages) {
				end = effectiveInternshipDeadline(flow, terms.Stages[i+1])
			}
			return effectiveInternshipDeadline(flow, stage), end, nil
		}
	}
	return "", "", domainerrors.ErrAgreementNotFound
}

func canChangeInternshipDeadline(row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, now time.Time) bool {
	return internshipEnrolled(row, flow) && row.Active && flow.Settlement == nil && !openAgreementDispute(flow) &&
		(row.Status == entities.AgreementScheduled || agreementInWork(row, now))
}

func requestInternshipDeadline(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.InternshipDeadlineInput) (*entities.InternshipDeadlineRequest, error) {
	if internshipAgreementVersion(flow) == nil || !agreementParty(actor) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	now := tx.NowFunc()
	if !canChangeInternshipDeadline(row, flow, now) || pendingInternshipDeadline(flow) != nil {
		return nil, domainerrors.ErrAgreementConflict
	}
	old, limit, err := internshipDeadlineBounds(row, flow, input.StageID)
	if err != nil {
		return nil, err
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if _, err := agreementDate(input.ProposedDeadline); err != nil || input.ProposedDeadline <= old ||
		input.ProposedDeadline < now.In(agreementTimeZone).Format(time.DateOnly) ||
		(limit != "" && input.ProposedDeadline > limit) || input.Reason == "" {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	request := entities.InternshipDeadlineRequest{ID: uint64(len(flow.InternshipDeadlineRequests) + 1),
		InternshipDeadlineInput: input, OldDeadline: old, RequestedBy: actor.Role, Status: "pending", CreatedAt: now}
	flow.InternshipDeadlineRequests = append(flow.InternshipDeadlineRequests, request)
	return &request, nil
}

func decideInternshipDeadline(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, id uint64, input entities.InternshipDeadlineDecision) (*entities.InternshipDeadlineRequest, error) {
	if internshipAgreementVersion(flow) == nil || !agreementParty(actor) || id == 0 || id > uint64(len(flow.InternshipDeadlineRequests)) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	request := &flow.InternshipDeadlineRequests[id-1]
	now := tx.NowFunc()
	if !canChangeInternshipDeadline(row, flow, now) || request.Status != "pending" || actor.Role == request.RequestedBy {
		return nil, domainerrors.ErrAgreementConflict
	}
	reason := strings.TrimSpace(input.Reason)
	switch input.Decision {
	case "approve":
		old, limit, err := internshipDeadlineBounds(row, flow, request.StageID)
		if err != nil {
			return nil, err
		}
		if old != request.OldDeadline || (limit != "" && request.ProposedDeadline > limit) ||
			request.ProposedDeadline < now.In(agreementTimeZone).Format(time.DateOnly) {
			return nil, domainerrors.ErrAgreementConflict
		}
		if request.StageID == "" {
			end, err := agreementDate(request.ProposedDeadline)
			if err != nil {
				return nil, err
			}
			row.EndsAt = &end
			if err := tx.Save(row).Error; err != nil {
				return nil, err
			}
		}
		request.Status = "approved"
	case "reject":
		if reason == "" {
			return nil, domainerrors.ErrInvalidJobApplication
		}
		request.Status = "rejected"
	default:
		return nil, domainerrors.ErrInvalidJobApplication
	}
	request.DecisionReason, request.DecidedAt = reason, &now
	return request, nil
}

func internshipExecution(row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, terms *entities.InternshipTerms, now time.Time) *entities.InternshipProgress {
	view := internshipProgress(flow, terms)
	view.Stages = make([]entities.InternshipStageProgress, 0, len(terms.Stages))
	view.OriginalEndDate = terms.EndDate
	if row.EndsAt != nil {
		view.EffectiveEndDate = row.EndsAt.In(agreementTimeZone).Format(time.DateOnly)
	}
	for _, stage := range terms.Stages {
		progress := entities.InternshipStageProgress{StageID: stage.ID, Status: "locked",
			OriginalDeadline: stage.Deadline, EffectiveDeadline: effectiveInternshipDeadline(flow, stage)}
		original, originalErr := agreementDate(progress.OriginalDeadline)
		effective, effectiveErr := agreementDate(progress.EffectiveDeadline)
		if originalErr == nil && effectiveErr == nil {
			progress.DeadlineDeltaDays = int(effective.Sub(original).Hours() / 24)
		}
		if internshipStageApproved(flow, stage.ID) {
			progress.Status = "approved"
		} else if stage.ID == view.CurrentStageID && agreementInWork(row, now) {
			progress.Status = "ready"
			cutoff := effective.AddDate(0, 0, 1)
			submittedOnTime := false
			for i := len(flow.Deliveries) - 1; i >= 0; i-- {
				delivery := flow.Deliveries[i]
				if delivery.StageID != stage.ID {
					continue
				}
				switch delivery.Decision {
				case "":
					progress.Status = "awaiting_review"
					submittedOnTime = delivery.CreatedAt.Before(cutoff)
					if delivery.ReceivedOn != "" {
						submittedOnTime = delivery.ReceivedOn <= progress.EffectiveDeadline
					}
				case "request_revision":
					progress.Status = "revision_requested"
					if delivery.RevisionDeadline != nil {
						cutoff = *delivery.RevisionDeadline
					}
				}
				break
			}
			progress.DueSoon = now.Before(cutoff) && cutoff.Sub(now) <= 48*time.Hour && progress.Status != "awaiting_review"
			if effectiveErr == nil && !now.Before(cutoff) {
				progress.DelayAttributedTo = "intern"
				if submittedOnTime {
					progress.DelayAttributedTo = "employer"
				}
			}
		}
		view.Stages = append(view.Stages, progress)
	}
	return view
}

func canCloseInternshipPartially(row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, now time.Time) bool {
	return row.EndsAt != nil && agreementInWork(row, now) && canChangeInternshipDeadline(row, flow, now) &&
		!awaitingDeliveryDecision(flow) && pendingInternshipDeadline(flow) == nil &&
		now.In(agreementTimeZone).Format(time.DateOnly) > row.EndsAt.In(agreementTimeZone).Format(time.DateOnly)
}

func closeInternshipPartially(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.AgreementReasonInput) (*entities.InternshipPartialCompletion, error) {
	version := internshipAgreementVersion(flow)
	if version == nil || !employerActor(actor) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	now := tx.NowFunc()
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	if partial := flow.InternshipPartialCompletion; partial != nil && partial.Reason == reason {
		return partial, nil
	}
	if !canCloseInternshipPartially(row, flow, now) || currentInternshipStage(flow, version.Internship.Internship) == nil {
		return nil, domainerrors.ErrAgreementConflict
	}
	partial := &entities.InternshipPartialCompletion{Reason: reason, ClosedAt: now}
	flow.InternshipPartialCompletion = partial
	if row.PaymentMode == entities.InternshipUnpaid {
		return partial, closeAgreement(tx, row, entities.AgreementEndedCancelled, now)
	}
	var installments []models.AgreementInstallmentRow
	if err := tx.Where("contract_id = ?", row.ID).Order("number").Find(&installments).Error; err != nil {
		return nil, err
	}
	var unpaidEarned int64
	for _, item := range installments {
		payable := int64(0)
		if row.PaymentMode == entities.InternshipEnd {
			for _, stage := range version.Internship.Internship.Stages {
				if internshipStageApproved(flow, stage.ID) {
					payable += int64(stage.PaymentPercent)
				}
			}
			payable = installmentPercentage(row.AmountToman, payable)
			item.PayableToman = &payable
		} else if internshipStageApproved(flow, item.StageID) {
			payable = item.AmountToman
		}
		if payable == 0 {
			item.PayoutStatus = "unearned"
		} else {
			partial.EarnedToman += payable
			if item.PayoutStatus != "completed" {
				item.PayoutDueAt = now
				unpaidEarned += payable
			}
		}
		if err := tx.Save(&item).Error; err != nil {
			return nil, err
		}
	}
	partial.RemainingHeldToman = row.HeldAmountToman - unpaidEarned
	if partial.RemainingHeldToman < 0 {
		return nil, domainerrors.ErrAgreementConflict
	}
	flow.Settlement = &entities.AgreementSettlement{Status: "pending", SeekerAmountToman: partial.EarnedToman, EmployerAmountToman: partial.RemainingHeldToman}
	row.Status, row.Reason = entities.AgreementEndedCancelled, reason
	if partial.RemainingHeldToman == 0 && unpaidEarned == 0 {
		flow.Settlement.Status, flow.Settlement.RecordedAt = "completed", &now
		return partial, closeAgreement(tx, row, entities.AgreementEndedCancelled, now)
	}
	return partial, tx.Save(row).Error
}

func installmentPercentage(amount, percent int64) int64 {
	return amount/100*percent + amount%100*percent/100
}

func internshipPayableAmount(item *entities.AgreementInstallment) int64 {
	if item.PayableToman != nil {
		return *item.PayableToman
	}
	return item.AmountToman
}
