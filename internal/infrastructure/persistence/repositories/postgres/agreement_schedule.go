package postgres

import (
	"context"
	"encoding/json"
	"time"
	_ "time/tzdata"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

var agreementTimeZone = entities.AgreementTimeZone()

func agreementDate(value string) (time.Time, error) {
	return time.ParseInLocation(time.DateOnly, value, agreementTimeZone)
}

// Internship months stay on the same day when possible and use the month's last day otherwise.
func agreementMonth(start time.Time, months int) time.Time {
	first := time.Date(start.Year(), start.Month()+time.Month(months), 1, 0, 0, 0, 0, start.Location())
	last := first.AddDate(0, 1, -1)
	return first.AddDate(0, 0, min(start.Day(), last.Day())-1)
}

func agreementDeadline(now, cutoff time.Time) *time.Time {
	deadline := now.Add(48 * time.Hour)
	if cutoff.Before(deadline) {
		deadline = cutoff
	}
	return &deadline
}

func seekerCutoff(agreement *models.WorkAgreementRow) time.Time {
	if agreement.SeekerDecisionDeadline != nil {
		return *agreement.SeekerDecisionDeadline
	}
	return *agreementDeadline(agreement.CreatedAt, agreement.Entity().ActivationCutoff())
}

func paymentCutoff(agreement *models.WorkAgreementRow) time.Time {
	cutoff := agreement.Entity().ActivationCutoff()
	if agreement.PaymentDeadline != nil && agreement.PaymentDeadline.Before(cutoff) {
		return *agreement.PaymentDeadline
	}
	return cutoff
}

func internshipPlan(tx *gorm.DB, agreement *models.WorkAgreementRow) error {
	if agreement.OpportunityType != entities.InternshipPosting || agreement.PaymentMode == entities.InternshipUnpaid {
		return nil
	}
	var details entities.JobPostingDetails
	if err := json.Unmarshal(agreement.Terms, &details); err != nil {
		return err
	}
	if details.Internship == nil || details.Internship.DurationMonths < 1 || agreement.EndsAt == nil {
		return domainerrors.ErrAgreementConflict
	}
	if details.Internship.UsesDeliveryPlan() {
		return createInternshipFundingPlan(tx, agreement, details.Internship)
	}
	months := details.Internship.DurationMonths
	count := months
	if agreement.PaymentMode == entities.InternshipEnd || agreement.PaymentMode == entities.InternshipUpfront {
		count = 1
	}
	start := agreement.StartsAt.In(agreementTimeZone)
	rows := make([]models.AgreementInstallmentRow, 0, count)
	for index := 0; index < count; index++ {
		due, payout := agreementMonth(start, index), agreementMonth(start, index+1)
		switch agreement.PaymentMode {
		case entities.InternshipFundedMonthly:
			due = start
		case entities.InternshipUpfront:
			payout = start
		case entities.InternshipEnd:
			due, payout = *agreement.EndsAt, *agreement.EndsAt
		}
		amount := agreement.AmountToman / int64(count)
		if index == count-1 {
			amount += agreement.AmountToman % int64(count)
		}
		rows = append(rows, models.AgreementInstallmentRow{AgreementInstallment: entities.AgreementInstallment{
			ContractID: agreement.ID, Number: index + 1, AmountToman: amount, DueAt: due, PayoutDueAt: payout,
			FundingStatus: "pending", PayoutStatus: "pending",
		}})
	}
	return tx.Create(&rows).Error
}

func setupApprovedAgreement(tx *gorm.DB, agreement *models.WorkAgreementRow, now time.Time) error {
	agreement.PaymentDeadline = nil
	if err := internshipPlan(tx, agreement); err != nil {
		return err
	}
	if agreement.PaymentMode == entities.InternshipUnpaid {
		return schedulePaidAgreement(tx, agreement, now)
	}
	if agreement.PaymentMode == entities.InternshipEnd {
		workflow, err := loadWorkflow(tx, agreement)
		if err != nil {
			return err
		}
		if internshipAgreementVersion(&workflow.State) == nil {
			return schedulePaidAgreement(tx, agreement, now)
		}
	}
	agreement.Status = entities.AwaitingEmployerPayment
	agreement.PaymentDeadline = agreementDeadline(now, agreement.Entity().ActivationCutoff())
	return tx.Save(agreement).Error
}

func readPaymentSchedule(tx *gorm.DB, agreement *models.WorkAgreementRow) (*entities.AgreementPaymentSchedule, error) {
	schedule := &entities.AgreementPaymentSchedule{
		Mode: agreement.PaymentMode, TotalToman: agreement.AmountToman, Installments: []entities.AgreementInstallment{},
	}
	var rows []models.AgreementInstallmentRow
	if err := tx.Where("contract_id = ?", agreement.ID).Order("number").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		installment := row.AgreementInstallment
		if installment.FundingStatus == "held" {
			schedule.FundedToman += installment.AmountToman
		}
		if installment.PayoutStatus == "completed" {
			schedule.PaidOutToman += internshipPayableAmount(&installment)
		}
		schedule.Installments = append(schedule.Installments, installment)
	}
	return schedule, nil
}

func (r *WorkAgreementRepository) PaymentSchedule(ctx context.Context, actor entities.AgreementActor, id uint64) (*entities.AgreementPaymentSchedule, error) {
	var agreement models.WorkAgreementRow
	db := r.db.WithContext(ctx)
	if err := scopedAgreements(db, actor).Take(&agreement, id).Error; err != nil {
		return nil, mapAgreementError(err)
	}
	if agreement.OpportunityType != entities.InternshipPosting {
		return nil, domainerrors.ErrAgreementNotFound
	}
	return readPaymentSchedule(db, &agreement)
}

func rescheduleInternship(tx *gorm.DB, agreement *models.WorkAgreementRow) error {
	var installments []models.AgreementInstallmentRow
	if err := tx.Where("contract_id = ?", agreement.ID).Find(&installments).Error; err != nil {
		return err
	}
	start := agreement.StartsAt.In(agreementTimeZone)
	for _, item := range installments {
		if item.PaidOutAt != nil {
			continue
		}
		item.DueAt = agreementMonth(start, item.Number-1)
		item.PayoutDueAt = agreementMonth(start, item.Number)
		switch agreement.PaymentMode {
		case entities.InternshipFundedMonthly:
			item.DueAt = start
		case entities.InternshipUpfront:
			item.PayoutDueAt = start
		case entities.InternshipEnd:
			item.DueAt, item.PayoutDueAt = *agreement.EndsAt, *agreement.EndsAt
		}
		if err := tx.Save(&item).Error; err != nil {
			return err
		}
	}
	return nil
}
