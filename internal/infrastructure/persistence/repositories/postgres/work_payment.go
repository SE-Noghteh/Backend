package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func (r *WorkAgreementRepository) ReservePayment(ctx context.Context, employerID, agreementID uint64, key string) (*entities.WorkPayment, error) {
	var payment models.WorkPaymentRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		agreement, err := lockAgreement(tx, agreementID)
		if err != nil {
			return err
		}
		if agreement.EmployerID != employerID {
			return domainerrors.ErrAgreementNotFound
		}
		err = tx.Where("work_agreement_id = ? AND idempotency_key = ?", agreementID, key).Take(&payment).Error
		if err == nil {
			if payment.Status == entities.PaymentPending && (agreement.Status != entities.AwaitingEmployerPayment || !tx.NowFunc().Before(agreement.StartsAt)) {
				return domainerrors.ErrAgreementConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if agreement.Status != entities.AwaitingEmployerPayment || !tx.NowFunc().Before(agreement.StartsAt) {
			return domainerrors.ErrAgreementConflict
		}
		var count int64
		if err := tx.Model(&models.WorkPaymentRow{}).Where("work_agreement_id = ? AND status <> ?", agreementID, entities.PaymentFailed).
			Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return domainerrors.ErrAgreementConflict
		}
		payment = models.WorkPaymentRow{
			ID: rand.Text(), WorkAgreementID: agreementID, IdempotencyKey: key,
			AmountToman: agreement.AmountToman, ExpiresAt: agreement.StartsAt, Status: entities.PaymentPending,
		}
		return tx.Create(&payment).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = domainerrors.ErrAgreementNotFound
	}
	return payment.Entity(), err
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
		if payment.Status == entities.PaymentHeld || payment.Status == entities.PaymentSimulated || payment.Status == entities.PaymentReconciliation || verified.Status == "pending" {
			return nil
		}
		if verified.Status == "failed" {
			payment.Status, payment.PaymentURL = entities.PaymentFailed, ""
			return tx.Save(&payment).Error
		}
		now := tx.NowFunc()
		wasPending := payment.Status == entities.PaymentPending
		payment.GatewayReference, payment.PaidAt, payment.VerifiedAmountToman = &verified.Reference, &verified.PaidAt, &verified.AmountToman
		payment.Status, payment.PaymentURL = entities.PaymentReconciliation, ""
		if payment.AmountToman == verified.AmountToman && verified.PaidAt.Before(agreement.StartsAt) && !verified.PaidAt.After(now) &&
			now.Before(agreement.StartsAt) && agreement.Status == entities.AwaitingEmployerPayment && payment.AmountToman == agreement.AmountToman &&
			wasPending {
			payment.Status = entities.PaymentHeld
			agreement.FundedAt, agreement.HeldAmountToman = &now, payment.AmountToman
			if err := schedulePaidAgreement(tx, agreement, now); err != nil {
				return err
			}
		}
		return tx.Save(&payment).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = domainerrors.ErrAgreementNotFound
	}
	return payment.Entity(), err
}

func schedulePaidAgreement(tx *gorm.DB, agreement *models.WorkAgreementRow, now time.Time) error {
	agreement.Status = entities.AgreementScheduled
	if err := tx.Save(agreement).Error; err != nil {
		return err
	}
	if err := tx.Model(&models.JobPostingModel{}).Where("id = ?", agreement.JobPostingID).Update("status", "closed").Error; err != nil {
		return err
	}
	if err := tx.Table("job_applications").Where("id = ?", agreement.JobApplicationID).
		Updates(map[string]any{"status": entities.JobApplicationSelected, "updated_at": now}).Error; err != nil {
		return err
	}
	if err := tx.Table("job_applications").Where("job_posting_id = ? AND status = ?", agreement.JobPostingID, entities.JobApplicationPending).
		Updates(map[string]any{"status": entities.JobApplicationClosed, "closed_reason": "posting_filled", "updated_at": now}).Error; err != nil {
		return err
	}
	return nil
}

func (r *WorkAgreementRepository) SimulatePayment(ctx context.Context, employerID, agreementID uint64) (*entities.WorkPayment, error) {
	var payment models.WorkPaymentRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		agreement, err := lockAgreement(tx, agreementID)
		if err != nil {
			return err
		}
		if agreement.EmployerID != employerID {
			return domainerrors.ErrAgreementNotFound
		}

		const simulationKey = "$simulation"
		err = tx.Where("work_agreement_id = ? AND idempotency_key = ?", agreementID, simulationKey).Take(&payment).Error
		if err == nil {
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		now := tx.NowFunc()
		if agreement.Status != entities.AwaitingEmployerPayment || !now.Before(agreement.StartsAt) {
			return domainerrors.ErrAgreementConflict
		}
		// In the local simulator, a reservation from an earlier unavailable gateway
		// can be bypassed. A checkout URL or verified transaction always blocks it.
		var count int64
		if err := tx.Model(&models.WorkPaymentRow{}).Where("work_agreement_id = ? AND status <> ? AND (status <> ? OR COALESCE(payment_url, '') <> '')",
			agreementID, entities.PaymentFailed, entities.PaymentPending).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return domainerrors.ErrAgreementConflict
		}
		payment = models.WorkPaymentRow{
			ID: rand.Text(), WorkAgreementID: agreementID, IdempotencyKey: simulationKey,
			AmountToman: agreement.AmountToman, ExpiresAt: agreement.StartsAt, Status: entities.PaymentSimulated,
		}
		if err := tx.Create(&payment).Error; err != nil {
			return err
		}
		return schedulePaidAgreement(tx, agreement, now)
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = domainerrors.ErrAgreementNotFound
	}
	return payment.Entity(), err
}
