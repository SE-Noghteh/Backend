package postgres

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func editPostingWorkPlan(status entities.WorkAgreementStatus, flow *entities.WorkCollaboration) bool {
	return flow.PostingPlan && (status == entities.AwaitingWorkPlanReview || status == entities.AwaitingWorkPlan)
}

func setPostingWorkPlan(tx *gorm.DB, row *models.WorkAgreementRow, state *entities.WorkCollaboration, details entities.JobPostingDetails) error {
	start, startErr := agreementDate(details.StartDate)
	end, endErr := agreementDate(details.DeliveryDeadline)
	if startErr != nil || endErr != nil || end.Before(start) || details.BudgetToman <= 0 {
		return domainerrors.ErrAgreementConflict
	}
	seeker, err := NewJobSeekerRepository(tx).FindByID(tx.Statement.Context, row.JobSeekerID)
	if err != nil {
		return err
	}
	if seeker == nil {
		return domainerrors.ErrAgreementConflict
	}
	age, err := seeker.AgeAt(tx.NowFunc())
	if err != nil {
		return err
	}
	if !details.AllowsApplicantAge(age) {
		return domainerrors.ErrJobApplicationAgeIneligible
	}
	versions := details.Versions
	if len(versions) == 0 {
		versions = []entities.WorkVersionInput{{
			Title: "تحویل نهایی", Description: details.ExpectedOutput, DeliveryDate: details.DeliveryDeadline, PaymentPercent: 100,
		}}
	}
	if err := entities.ValidateWorkVersions(versions, details.StartDate, details.DeliveryDeadline); err != nil {
		return domainerrors.ErrAgreementConflict
	}
	state.PostingPlan, state.ExpectedOutput, state.DeliveryFormat = true, details.ExpectedOutput, details.DeliveryFormat
	state.Terms = &entities.WorkTerms{
		AmountToman: details.BudgetToman, StartDate: details.StartDate, DeliveryDeadline: details.DeliveryDeadline,
		RequiresParentApproval: age < 18, ReleaseMode: details.ReleaseMode.OrDefault(),
	}
	state.DeliveryPlans = append(state.DeliveryPlans, entities.WorkDeliveryPlan{
		Revision: len(state.DeliveryPlans) + 1, Versions: versions, SubmittedAt: tx.NowFunc(),
	})
	row.StartsAt, row.EndsAt = start, &end
	row.AmountToman, row.RequiresParentApproval = details.BudgetToman, age < 18
	row.Status = entities.AwaitingWorkPlanReview
	return nil
}

// The posting is already locked by the edit transaction. Agreement reviews lock
// the same posting before changing the approved revision.
func refreshPostingWorkPlan(tx *gorm.DB, posting *entities.JobPosting, current models.JobPostingModel, details entities.JobPostingDetails) (bool, error) {
	var agreement models.WorkAgreementRow
	err := tx.Where("job_posting_id = ? AND active", posting.ID).Take(&agreement).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !details.HasPostingPlan() || !agreement.VersionedWork {
		return false, domainerrors.ErrAgreementConflict
	}
	var flow models.WorkCollaborationRow
	if err := tx.Take(&flow, "contract_id = ?", agreement.ID).Error; err != nil {
		return false, err
	}
	if !editPostingWorkPlan(agreement.Status, &flow.State) {
		return false, domainerrors.ErrAgreementConflict
	}
	var previous entities.JobPostingDetails
	if err := json.Unmarshal(current.Details, &previous); err != nil {
		return false, err
	}
	if current.Title == posting.Title && current.Description == posting.Description &&
		reflect.DeepEqual(previous, details) && slices.Equal(current.Attachments, posting.Attachments) {
		return true, nil
	}
	agreement.Title, agreement.Description, agreement.Terms = posting.Title, posting.Description, posting.Details
	if err := setPostingWorkPlan(tx, &agreement, &flow.State, details); err != nil {
		return false, err
	}
	if err := tx.Save(&flow).Error; err != nil {
		return false, err
	}
	return true, tx.Save(&agreement).Error
}
