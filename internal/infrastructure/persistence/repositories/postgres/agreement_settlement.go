package postgres

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func finishAgreement(tx *gorm.DB, row *models.WorkAgreementRow, status entities.WorkAgreementStatus) error {
	row.Status, row.Active = status, false
	return tx.Save(row).Error
}

func closeAgreement(tx *gorm.DB, row *models.WorkAgreementRow, status entities.WorkAgreementStatus, now time.Time) error {
	if err := finishAgreement(tx, row, status); err != nil {
		return err
	}
	return tx.Table("job_applications").Where("id = ?", row.JobApplicationID).
		Updates(map[string]any{"status": entities.JobApplicationClosed, "closed_reason": status, "updated_at": now}).Error
}

func createAgreementDispute(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, reason string, deliveryID uint64) (*entities.AgreementDispute, error) {
	if !row.Active || openAgreementDispute(flow) {
		return nil, domainerrors.ErrAgreementConflict
	}
	index := models.AgreementDisputeIndex{ContractID: row.ID}
	if err := tx.Create(&index).Error; err != nil {
		return nil, err
	}
	flow.Dispute = &entities.AgreementDispute{ID: index.ID, OpenedBy: actor.Role, Reason: reason,
		Status: "under_review", DeliveryID: deliveryID, CreatedAt: tx.NowFunc()}
	return flow.Dispute, nil
}

func decideAgreementDispute(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, id uint64, input entities.AgreementDecisionInput) (*entities.AgreementDispute, error) {
	dispute := flow.Dispute
	if dispute == nil || dispute.ID != id {
		return nil, domainerrors.ErrAgreementNotFound
	}
	if dispute.Status != "under_review" || !row.Active {
		return nil, domainerrors.ErrAgreementConflict
	}
	if input.SeekerAmountToman < 0 || input.EmployerAmountToman < 0 {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	now := tx.NowFunc()
	switch input.Decision {
	case "continue", "request_revision":
		if input.SeekerAmountToman != 0 || input.EmployerAmountToman != 0 {
			return nil, domainerrors.ErrInvalidJobApplication
		}
		if input.Decision == "request_revision" {
			if len(flow.Deliveries) == 0 || strings.TrimSpace(input.Comment) == "" || input.RevisionDeadline == nil || !input.RevisionDeadline.After(now) {
				return nil, domainerrors.ErrInvalidJobApplication
			}
			delivery := &flow.Deliveries[len(flow.Deliveries)-1]
			delivery.Decision, delivery.Comment, delivery.RevisionDeadline, delivery.DecidedAt =
				"request_revision", strings.TrimSpace(input.Comment), input.RevisionDeadline, &now
			flow.Settlement = nil
		}
	case "approve", "cancel", "resolve":
		if version := internshipAgreementVersion(flow); version != nil && input.Decision == "approve" {
			if dispute.DeliveryID == 0 || dispute.DeliveryID != uint64(len(flow.Deliveries)) ||
				input.SeekerAmountToman != 0 || input.EmployerAmountToman != 0 || pendingInternshipDeadline(flow) != nil {
				return nil, domainerrors.ErrAgreementConflict
			}
			delivery := &flow.Deliveries[dispute.DeliveryID-1]
			delivery.Decision, delivery.Comment, delivery.DecidedAt = "approve", strings.TrimSpace(input.Comment), &now
			if err := approveInternshipStage(tx, row, flow, version.Internship.Internship, delivery.StageID, now); err != nil {
				return nil, err
			}
			break
		}
		if input.SeekerAmountToman != row.HeldAmountToman-input.EmployerAmountToman {
			return nil, domainerrors.ErrInvalidJobApplication
		}
		if input.Decision == "approve" && len(flow.Deliveries) > 0 {
			delivery := &flow.Deliveries[len(flow.Deliveries)-1]
			delivery.Decision, delivery.Comment, delivery.DecidedAt = "approve", strings.TrimSpace(input.Comment), &now
		}
		if row.HeldAmountToman == 0 && (input.Decision != "approve" || row.PaymentMode == entities.InternshipUnpaid) {
			status := entities.AgreementEndedCancelled
			if input.Decision == "approve" {
				status = entities.AgreementCompleted
			}
			if err := finishAgreement(tx, row, status); err != nil {
				return nil, err
			}
		} else {
			flow.Settlement = &entities.AgreementSettlement{Status: "pending",
				SeekerAmountToman: input.SeekerAmountToman, EmployerAmountToman: input.EmployerAmountToman}
		}
	default:
		return nil, domainerrors.ErrInvalidJobApplication
	}
	dispute.Status, dispute.Decision, dispute.Comment, dispute.DecidedBy, dispute.DecidedAt =
		"resolved", input.Decision, strings.TrimSpace(input.Comment), actor.Username, &now
	dispute.SeekerAmountToman, dispute.EmployerAmountToman = input.SeekerAmountToman, input.EmployerAmountToman
	flow.Disputes = append(flow.Disputes, *dispute)
	return dispute, nil
}

func finishPaidInternship(tx *gorm.DB, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, now time.Time) error {
	if row.OpportunityType != entities.InternshipPosting || row.PaymentMode == entities.InternshipUnpaid ||
		flow.Settlement == nil || flow.InternshipPartialCompletion != nil {
		return nil
	}
	var outstanding int64
	if err := tx.Model(&models.AgreementInstallmentRow{}).Where("contract_id = ? AND payout_status <> ?", row.ID, "completed").
		Count(&outstanding).Error; err != nil {
		return err
	}
	if outstanding != 0 {
		return nil
	}
	flow.Settlement.Status, flow.Settlement.RecordedAt, flow.Settlement.SeekerAmountToman = "completed", &now, row.AmountToman
	if err := issueInternshipCertificate(tx, row, flow, now); err != nil {
		return err
	}
	return finishAgreement(tx, row, entities.AgreementCompleted)
}

func recordAgreementSettlement(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.AgreementSettlementInput) (any, error) {
	if openAgreementDispute(flow) || (input.InstallmentID != 0 && input.ChangeRequestID != 0) {
		return nil, domainerrors.ErrAgreementConflict
	}
	if input.Destination == "" {
		input.Destination = "external"
	}
	reference := strings.TrimSpace(input.Reference)
	if input.Status == "completed" && reference == "" {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	now := tx.NowFunc()
	if input.ChangeRequestID != 0 {
		return recordAgreementChangeRefund(tx, actor, row, flow, input, reference)
	}
	if input.InstallmentID != 0 {
		var installment models.AgreementInstallmentRow
		if err := tx.Where("contract_id = ?", row.ID).Take(&installment, input.InstallmentID).Error; err != nil {
			return nil, err
		}
		if installment.PayoutStatus == "completed" {
			if input.Status == "completed" && installment.PayoutReference == reference {
				return &installment.AgreementInstallment, sameAgreementTransfer(tx, row.ID, reference, input)
			}
			return nil, domainerrors.ErrAgreementConflict
		}
		if flow.Dispute != nil && flow.Dispute.Status == "resolved" &&
			(flow.Dispute.Decision == "cancel" || flow.Dispute.Decision == "resolve") {
			return nil, domainerrors.ErrAgreementConflict
		}
		if version := internshipAgreementVersion(flow); version != nil && installment.StageID != "" && !internshipStageApproved(flow, installment.StageID) {
			return nil, domainerrors.ErrAgreementConflict
		}
		if !row.Active || installment.PayoutStatus == "unearned" || installment.FundingStatus != "held" || now.Before(installment.PayoutDueAt) ||
			(row.PaymentMode == entities.InternshipEnd && flow.Settlement == nil) {
			return nil, domainerrors.ErrAgreementConflict
		}
		payable := internshipPayableAmount(&installment.AgreementInstallment)
		if input.SeekerAmountToman != payable || input.EmployerAmountToman != 0 || payable > row.HeldAmountToman {
			return nil, domainerrors.ErrInvalidJobApplication
		}
		installment.PayoutStatus = input.Status
		if input.Status == "completed" {
			if err := saveAgreementTransfer(tx, row, reference, actor.Username, input, ""); err != nil {
				return nil, err
			}
			installment.PaidOutAt, installment.PayoutReference = &now, reference
			row.HeldAmountToman -= payable
			if err := tx.Save(row).Error; err != nil {
				return nil, err
			}
		}
		if err := tx.Save(&installment).Error; err != nil {
			return nil, err
		}
		if flow.InternshipPartialCompletion != nil && row.HeldAmountToman == 0 {
			flow.Settlement.Status, flow.Settlement.RecordedAt = "completed", &now
			if err := closeAgreement(tx, row, entities.AgreementEndedCancelled, now); err != nil {
				return nil, err
			}
		}
		if err := finishPaidInternship(tx, row, flow, now); err != nil {
			return nil, err
		}
		return &installment.AgreementInstallment, nil
	}
	if flow.InternshipPartialCompletion != nil {
		return recordInternshipRemainder(tx, actor, row, flow, input, reference)
	}
	settlement := flow.Settlement
	if settlement == nil {
		return nil, domainerrors.ErrAgreementConflict
	}
	if settlement.Status == "completed" {
		if input.Status == "completed" && settlement.Reference == reference {
			return settlement, sameAgreementTransfer(tx, row.ID, reference, input)
		}
		return nil, domainerrors.ErrAgreementConflict
	}
	resolvedDispute := flow.Dispute != nil && flow.Dispute.Status == "resolved" &&
		(flow.Dispute.Decision == "resolve" || flow.Dispute.Decision == "cancel" || flow.Dispute.Decision == "approve")
	if row.OpportunityType == entities.InternshipPosting && !resolvedDispute {
		return nil, domainerrors.ErrAgreementConflict
	}
	if input.SeekerAmountToman != settlement.SeekerAmountToman || input.EmployerAmountToman != settlement.EmployerAmountToman ||
		input.SeekerAmountToman != row.HeldAmountToman-input.EmployerAmountToman {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	settlement.Status, settlement.Reference, settlement.RecordedBy, settlement.RecordedAt = input.Status, reference, actor.Username, &now
	if input.Status == "completed" {
		if err := saveAgreementTransfer(tx, row, reference, actor.Username, input, ""); err != nil {
			return nil, err
		}
		row.HeldAmountToman = 0
		status := entities.AgreementCompleted
		if resolvedDispute && flow.Dispute.Decision != "approve" {
			status = entities.AgreementEndedCancelled
		}
		if err := finishAgreement(tx, row, status); err != nil {
			return nil, err
		}
	}
	return settlement, nil
}

func saveAgreementTransfer(tx *gorm.DB, row *models.WorkAgreementRow, reference, username string, input entities.AgreementSettlementInput, reason string) error {
	if input.Destination == "external" {
		if err := claimBankReference(tx, reference); err != nil {
			if err == domainerrors.ErrFinanceConflict {
				return domainerrors.ErrAgreementConflict
			}
			return err
		}
	}
	record := models.AgreementTransferRow{
		Reference: reference, ContractID: row.ID, RecordedBy: username, Destination: input.Destination, Reason: reason,
		SeekerAmountToman: input.SeekerAmountToman, EmployerAmountToman: input.EmployerAmountToman,
	}
	result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&record)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return domainerrors.ErrAgreementConflict
	}
	if input.Destination == "wallet" {
		if err := creditAgreementSettlement(tx, entities.FinanceOwner{Side: entities.FinanceSeeker, ID: row.JobSeekerID}, "settlement:", reference, username, reason, input.SeekerAmountToman); err != nil {
			return err
		}
		return creditAgreementSettlement(tx, entities.FinanceOwner{Side: entities.FinanceEmployer, ID: row.EmployerID}, "refund:", reference, username, reason, input.EmployerAmountToman)
	}
	return nil
}

func creditAgreementSettlement(tx *gorm.DB, owner entities.FinanceOwner, prefix, reference, username, reason string, amount int64) error {
	if amount == 0 {
		return nil
	}
	balance, err := financeCredit(tx, owner, amount)
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(reference))
	return financeEvent(tx, owner, prefix+hex.EncodeToString(digest[:]), models.FinanceLedgerRow{
		Kind: "contract_settlement", Status: "completed", AmountToman: amount, BalanceAfterToman: &balance,
		Reference: reference, RecordedBy: username, Reason: reason,
	})
}

func sameAgreementTransfer(tx *gorm.DB, id uint64, reference string, input entities.AgreementSettlementInput) error {
	var count int64
	if err := tx.Model(&models.AgreementTransferRow{}).Where("contract_id = ? AND reference = ? AND destination = ? AND seeker_amount_toman = ? AND employer_amount_toman = ?",
		id, reference, input.Destination, input.SeekerAmountToman, input.EmployerAmountToman).Count(&count).Error; err != nil {
		return err
	}
	if count != 1 {
		return domainerrors.ErrAgreementConflict
	}
	return nil
}

func recordAgreementChangeRefund(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.AgreementSettlementInput, reference string) (*entities.AgreementChangeRequest, error) {
	if input.ChangeRequestID > uint64(len(flow.Changes)) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	change := &flow.Changes[input.ChangeRequestID-1]
	if change.Status == "approved" && change.FinancialReference == reference && reference != "" {
		return change, sameAgreementTransfer(tx, row.ID, reference, input)
	}
	if !row.Active || change.Status != "awaiting_refund" || flow.Settlement != nil ||
		row.HeldAmountToman < input.EmployerAmountToman {
		return nil, domainerrors.ErrAgreementConflict
	}
	if input.SeekerAmountToman != 0 || input.EmployerAmountToman != row.AmountToman-*change.Terms.AmountToman {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	if input.Status == "failed" {
		return change, nil
	}
	if err := saveAgreementTransfer(tx, row, reference, actor.Username, input, ""); err != nil {
		return nil, err
	}
	row.HeldAmountToman -= input.EmployerAmountToman
	change.FinancialReference = reference
	return change, activateAgreementChange(tx, row, flow, change)
}

func recordInternshipRemainder(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.AgreementSettlementInput, reference string) (*entities.AgreementSettlement, error) {
	settlement := flow.Settlement
	if settlement.Status == "completed" {
		if input.Status == "completed" && reference != "" && settlement.Reference == reference {
			return settlement, sameAgreementTransfer(tx, row.ID, reference, input)
		}
		return nil, domainerrors.ErrAgreementConflict
	}
	remainder := flow.InternshipPartialCompletion.RemainingHeldToman
	if row.HeldAmountToman != remainder || remainder <= 0 {
		return nil, domainerrors.ErrAgreementConflict
	}
	if input.EmployerAmountToman != remainder || input.SeekerAmountToman != 0 {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	now := tx.NowFunc()
	settlement.Status, settlement.RecordedAt, settlement.Reference, settlement.RecordedBy = input.Status, &now, reference, actor.Username
	if input.Status == "completed" {
		if err := saveAgreementTransfer(tx, row, reference, actor.Username, input, ""); err != nil {
			return nil, err
		}
		row.HeldAmountToman = 0
		if err := closeAgreement(tx, row, entities.AgreementEndedCancelled, now); err != nil {
			return nil, err
		}
	}
	return settlement, nil
}
