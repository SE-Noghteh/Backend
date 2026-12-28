package postgres

import (
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/infrastructure/persistence/models"
)

// Keep the public availability check and the locked acceptance check in sync.
const occupiedInternshipSeatSQL = `(work_agreements.status = 'completed' OR
	(work_agreements.active AND (` + agreementStatusSQL + `) <> 'expired'))`

const internshipReservedSeatsSQL = `(SELECT count(*) FROM work_agreements
	WHERE work_agreements.job_posting_id = job_postings.id AND ` + occupiedInternshipSeatSQL + `)`

const internshipCapacitySQL = `GREATEST(COALESCE((details#>>'{internship,capacity}')::integer, 1), 1)`
const internshipHasSeatsSQL = `(details->>'opportunity_type' <> 'internship' OR ` +
	internshipReservedSeatsSQL + ` < ` + internshipCapacitySQL + `)`

// Callers lock the posting before reading the count and reserving or releasing a seat.
func countInternshipSeats(tx *gorm.DB, postingID uint64) (int, error) {
	var count int64
	err := tx.Table("work_agreements").Where("job_posting_id = ? AND "+occupiedInternshipSeatSQL, postingID).Count(&count).Error
	return int(count), err
}

// Confirmation holds the posting lock, so the released seat cannot be claimed concurrently.
func canApplyLateInternshipPayment(tx *gorm.DB, agreement *models.WorkAgreementRow, now time.Time) (bool, error) {
	if agreement.EndsAt != nil && now.In(agreementTimeZone).Format(time.DateOnly) > agreement.EndsAt.In(agreementTimeZone).Format(time.DateOnly) {
		return false, nil
	}
	var capacity int
	err := tx.Model(&models.JobPostingModel{}).Where("id = ?", agreement.JobPostingID).
		Select(internshipCapacitySQL).Scan(&capacity).Error
	if err != nil {
		return false, err
	}
	occupied, err := countInternshipSeats(tx.Where("work_agreements.id <> ?", agreement.ID), agreement.JobPostingID)
	if err != nil {
		return false, err
	}
	return occupied < capacity, nil
}
