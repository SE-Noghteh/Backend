package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

type agreementPaymentTarget struct {
	amount      int64
	expiresAt   time.Time
	installment *models.AgreementInstallmentRow
	workflow    *models.AgreementWorkflowRow
	change      *entities.AgreementChangeRequest
}

func currentPaymentTarget(tx *gorm.DB, agreement *models.WorkAgreementRow, installmentID, changeID uint64, initialPaymentTime time.Time) (agreementPaymentTarget, error) {
	now := tx.NowFunc()
	if !agreement.Active {
		return agreementPaymentTarget{}, domainerrors.ErrAgreementConflict
	}
	if agreement.OpportunityType != entities.InternshipPosting || (installmentID == 0 && changeID == 0) {
		return agreementPaymentTarget{}, domainerrors.ErrAgreementConflict
	}
	workflow, err := loadWorkflow(tx, agreement)
	if err != nil {
		return agreementPaymentTarget{}, err
	}
	if openAgreementDispute(&workflow.State) {
		return agreementPaymentTarget{}, domainerrors.ErrAgreementConflict
	}
	if changeID != 0 {
		if changeID > uint64(len(workflow.State.Changes)) {
			return agreementPaymentTarget{}, domainerrors.ErrAgreementNotFound
		}
		change := &workflow.State.Changes[changeID-1]
		if change.Status != "awaiting_funding" || workflow.State.Settlement != nil {
			return agreementPaymentTarget{}, domainerrors.ErrAgreementConflict
		}
		return agreementPaymentTarget{amount: *change.Terms.AmountToman - agreement.AmountToman, expiresAt: now.Add(48 * time.Hour),
			workflow: workflow, change: change}, nil
	}
	var installment models.AgreementInstallmentRow
	if err := tx.Where("contract_id = ?", agreement.ID).Take(&installment, installmentID).Error; err != nil {
		return agreementPaymentTarget{}, err
	}
	if installment.FundingStatus == "held" || installment.FundingStatus == "simulated" ||
		((agreement.PaymentMode == entities.InternshipFundedMonthly || agreement.PaymentMode == entities.InternshipPerStage) && installment.Number != 1) {
		return agreementPaymentTarget{}, domainerrors.ErrAgreementConflict
	}
	target := agreementPaymentTarget{
		amount: installment.AmountToman, expiresAt: now.Add(48 * time.Hour), workflow: workflow, installment: &installment,
	}
	if agreement.Status == entities.AwaitingEmployerPayment {
		cutoff := paymentCutoff(agreement)
		if installment.Number != 1 || !initialPaymentTime.Before(cutoff) {
			return agreementPaymentTarget{}, domainerrors.ErrAgreementConflict
		}
		if agreement.PaymentMode == entities.InternshipFundedMonthly || agreement.PaymentMode == entities.InternshipPerStage {
			target.amount = agreement.AmountToman
		}
		target.expiresAt = cutoff
		return target, nil
	}
	if !agreementInWork(agreement, now) || now.Before(installment.DueAt) ||
		(agreement.PaymentMode == entities.InternshipEnd && workflow.State.Settlement == nil) {
		return agreementPaymentTarget{}, domainerrors.ErrAgreementConflict
	}
	return target, nil
}

func paymentTargetID(value *uint64) uint64 {
	if value == nil {
		return 0
	}
	return *value
}

func reserveAgreementPayment(tx *gorm.DB, employerID, agreementID, installmentID, changeID uint64, key string, simulated bool) (*entities.WorkPayment, error) {
	agreement, err := lockAgreement(tx, agreementID)
	if err != nil {
		return nil, err
	}
	if agreement.EmployerID != employerID || agreement.OpportunityType != entities.InternshipPosting {
		return nil, domainerrors.ErrAgreementNotFound
	}
	if installmentID == 0 && changeID == 0 {
		var first models.AgreementInstallmentRow
		if err := tx.Where("contract_id = ? AND number = 1", agreement.ID).Take(&first).Error; err != nil {
			return nil, err
		}
		installmentID = first.ID
	}
	var payment models.WorkPaymentRow
	err = tx.Where("work_agreement_id = ? AND idempotency_key = ?", agreementID, key).Take(&payment).Error
	if err == nil {
		if paymentTargetID(payment.InstallmentID) != installmentID || paymentTargetID(payment.ChangeRequestID) != changeID {
			return nil, domainerrors.ErrAgreementConflict
		}
		if payment.Status == entities.PaymentPending && !tx.NowFunc().Before(payment.ExpiresAt) {
			return payment.Entity(), nil
		}
		if payment.Status == entities.PaymentPending {
			if _, err := currentPaymentTarget(tx, agreement, installmentID, changeID, tx.NowFunc()); err != nil {
				return nil, err
			}
		}
		return payment.Entity(), nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	target, err := currentPaymentTarget(tx, agreement, installmentID, changeID, tx.NowFunc())
	if err != nil {
		return nil, err
	}
	query := tx.Model(&models.WorkPaymentRow{}).Where("work_agreement_id = ? AND COALESCE(installment_id, 0) = ? AND COALESCE(change_request_id, 0) = ? AND status <> ?",
		agreementID, installmentID, changeID, entities.PaymentFailed)
	if simulated {
		query = query.Where("status <> ? OR COALESCE(payment_url, '') <> ''", entities.PaymentPending)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return nil, err
	}
	if count != 0 {
		return nil, domainerrors.ErrAgreementConflict
	}
	payment = models.WorkPaymentRow{
		ID: rand.Text(), WorkAgreementID: agreementID, IdempotencyKey: key,
		AmountToman: target.amount, ExpiresAt: target.expiresAt, Status: entities.PaymentPending,
	}
	if installmentID != 0 {
		payment.InstallmentID = &installmentID
	}
	if changeID != 0 {
		payment.ChangeRequestID = &changeID
	}
	if simulated {
		payment.Status = entities.PaymentSimulated
	}
	if err := tx.Create(&payment).Error; err != nil {
		return nil, err
	}
	if !simulated && target.installment != nil && target.installment.FundingStatus == "failed" {
		if err := tx.Model(target.installment).Update("funding_status", "pending").Error; err != nil {
			return nil, err
		}
	}
	if simulated {
		if err := applyConfirmedPayment(tx, agreement, target, true); err != nil {
			return nil, err
		}
	}
	return payment.Entity(), nil
}

func (r *WorkAgreementRepository) ReservePayment(ctx context.Context, employerID, agreementID, installmentID, changeID uint64, key string) (*entities.WorkPayment, error) {
	var payment *entities.WorkPayment
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		payment, err = reserveAgreementPayment(tx, employerID, agreementID, installmentID, changeID, key, false)
		return err
	})
	return payment, mapAgreementError(err)
}

func (r *WorkAgreementRepository) SimulatePayment(ctx context.Context, employerID, agreementID, installmentID, changeID uint64) (*entities.WorkPayment, error) {
	if changeID != 0 {
		return nil, domainerrors.ErrAgreementConflict
	}
	var payment *entities.WorkPayment
	key := "$simulation"
	if installmentID != 0 {
		key = fmt.Sprintf("$simulation:%d", installmentID)
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		payment, err = reserveAgreementPayment(tx, employerID, agreementID, installmentID, 0, key, true)
		return err
	})
	return payment, mapAgreementError(err)
}

func (r *WorkAgreementRepository) SavePaymentURL(ctx context.Context, id, url string) (*entities.WorkPayment, error) {
	db := r.db.WithContext(ctx)
	if err := db.Model(&models.WorkPaymentRow{}).Where("id = ? AND status = ? AND payment_url = ''", id, entities.PaymentPending).
		Update("payment_url", url).Error; err != nil {
		return nil, err
	}
	var payment models.WorkPaymentRow
	err := db.Take(&payment, "id = ?", id).Error
	return payment.Entity(), err
}

func (r *WorkAgreementRepository) PaymentExists(ctx context.Context, id string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&models.WorkPaymentRow{}).Where("id = ?", id).Count(&count).Error
	return count != 0, err
}

func (r *WorkAgreementRepository) ConfirmPayment(ctx context.Context, id string, verified ports.VerifiedWorkPayment) (*entities.WorkPayment, error) {
	var payment models.WorkPaymentRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Take(&payment, "id = ?", id).Error; err != nil {
			return err
		}
		agreement, err := lockAgreement(tx, payment.WorkAgreementID)
		if err != nil {
			return err
		}
		if err := tx.Take(&payment, "id = ?", id).Error; err != nil {
			return err
		}
		if payment.Status == entities.PaymentHeld || payment.Status == entities.PaymentSimulated ||
			payment.Status == entities.PaymentReconciliation || verified.Status == "pending" {
			return nil
		}
		if verified.Status == "failed" {
			payment.Status, payment.PaymentURL = entities.PaymentFailed, ""
			if payment.InstallmentID != nil {
				if err := tx.Model(&models.AgreementInstallmentRow{}).Where("id = ? AND funding_status = ?", *payment.InstallmentID, "pending").
					Update("funding_status", "failed").Error; err != nil {
					return err
				}
			}
			return tx.Save(&payment).Error
		}
		wasPending := payment.Status == entities.PaymentPending
		payment.PaidAt, payment.VerifiedAmountToman = &verified.PaidAt, &verified.AmountToman
		payment.Status, payment.PaymentURL = entities.PaymentReconciliation, ""
		free, err := claimGatewayReference(tx, verified.Reference, payment.ID)
		if err != nil {
			return err
		}
		if !free {
			return tx.Save(&payment).Error
		}
		payment.GatewayReference = &verified.Reference
		now := tx.NowFunc()
		if wasPending && payment.AmountToman == verified.AmountToman && verified.PaidAt.Before(payment.ExpiresAt) && !verified.PaidAt.After(now) {
			target, err := currentPaymentTarget(tx, agreement, paymentTargetID(payment.InstallmentID), paymentTargetID(payment.ChangeRequestID), verified.PaidAt)
			if err != nil && !errors.Is(err, domainerrors.ErrAgreementConflict) && !errors.Is(err, gorm.ErrRecordNotFound) &&
				!errors.Is(err, domainerrors.ErrAgreementNotFound) {
				return err
			}
			if err == nil && target.amount == payment.AmountToman {
				if agreement.Status == entities.AwaitingEmployerPayment && !now.Before(paymentCutoff(agreement)) {
					available, err := canApplyLateInternshipPayment(tx, agreement, now)
					if err != nil {
						return err
					}
					if !available {
						return tx.Save(&payment).Error
					}
				}
				payment.Status = entities.PaymentHeld
				if err := tx.Save(&payment).Error; err != nil {
					return err
				}
				return applyConfirmedPayment(tx, agreement, target, false)
			}
		}
		return tx.Save(&payment).Error
	})
	return payment.Entity(), mapAgreementError(err)
}

func applyConfirmedPayment(tx *gorm.DB, row *models.WorkAgreementRow, target agreementPaymentTarget, simulated bool) error {
	now := tx.NowFunc()
	if !simulated {
		row.HeldAmountToman += target.amount
		if row.FundedAt == nil {
			row.FundedAt = &now
		}
	}
	if target.change != nil {
		if err := activateAgreementChange(tx, row, &target.workflow.State, target.change); err != nil {
			return err
		}
		return tx.Save(target.workflow).Error
	}
	target.installment.FundingStatus = "held"
	if simulated {
		target.installment.FundingStatus = "simulated"
	} else {
		target.installment.FundedAt = &now
	}
	if row.Status == entities.AwaitingEmployerPayment && (row.PaymentMode == entities.InternshipFundedMonthly || row.PaymentMode == entities.InternshipPerStage) {
		if err := tx.Model(&models.AgreementInstallmentRow{}).Where("contract_id = ?", row.ID).
			Updates(map[string]any{"funding_status": target.installment.FundingStatus, "funded_at": target.installment.FundedAt}).Error; err != nil {
			return err
		}
		return schedulePaidAgreement(tx, row, now)
	}
	if err := tx.Save(target.installment).Error; err != nil {
		return err
	}
	if row.Status == entities.AwaitingEmployerPayment {
		return schedulePaidAgreement(tx, row, now)
	}
	return tx.Save(row).Error
}
func schedulePaidAgreement(tx *gorm.DB, agreement *models.WorkAgreementRow, now time.Time) error {
	agreement.Status = entities.AgreementScheduled
	if err := tx.Save(agreement).Error; err != nil {
		return err
	}
	return selectAgreementApplicant(tx, agreement, now)
}

func selectAgreementApplicant(tx *gorm.DB, agreement *models.WorkAgreementRow, now time.Time) error {
	if agreement.OpportunityType != entities.InternshipPosting {
		if err := tx.Model(&models.JobPostingModel{}).Where("id = ?", agreement.JobPostingID).Update("status", "closed").Error; err != nil {
			return err
		}
	}
	if err := tx.Table("job_applications").Where("id = ?", agreement.JobApplicationID).
		Updates(map[string]any{"status": entities.JobApplicationSelected, "updated_at": now}).Error; err != nil {
		return err
	}
	if agreement.OpportunityType == entities.InternshipPosting {
		return nil
	}
	if err := tx.Table("job_applications").Where("job_posting_id = ? AND status = ?", agreement.JobPostingID, entities.JobApplicationPending).
		Updates(map[string]any{"status": entities.JobApplicationClosed, "closed_reason": "posting_filled", "updated_at": now}).Error; err != nil {
		return err
	}
	return nil
}
