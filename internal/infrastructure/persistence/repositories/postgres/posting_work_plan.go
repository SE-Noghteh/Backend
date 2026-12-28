package postgres

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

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

func revisePostingWorkPlan(tx *gorm.DB, row *models.WorkAgreementRow, flow *models.WorkCollaborationRow, input entities.WorkPlanInput) error {
	var details entities.JobPostingDetails
	if err := json.Unmarshal(row.Terms, &details); err != nil {
		return err
	}
	state := &flow.State
	if state.Terms == nil || len(state.DeliveryPlans) == 0 {
		return domainerrors.ErrAgreementConflict
	}
	terms := *state.Terms
	if changes := input.PostingTerms; changes != nil {
		if changes.AmountToman != nil {
			terms.AmountToman = *changes.AmountToman
			details.BudgetToman = terms.AmountToman
		}
		if changes.StartDate != nil {
			terms.StartDate = *changes.StartDate
			details.StartDate = terms.StartDate
		}
		if changes.DeliveryDeadline != nil {
			terms.DeliveryDeadline = *changes.DeliveryDeadline
			details.DeliveryDeadline = terms.DeliveryDeadline
		}
		if changes.ReleaseMode != nil {
			terms.ReleaseMode = *changes.ReleaseMode
			details.ReleaseMode = terms.ReleaseMode
		}
		if changes.ExpectedOutput != nil {
			details.ExpectedOutput = strings.TrimSpace(*changes.ExpectedOutput)
		}
		if changes.DeliveryFormat != nil {
			details.DeliveryFormat = strings.TrimSpace(*changes.DeliveryFormat)
		}
	}
	start, startErr := agreementDate(terms.StartDate)
	end, endErr := agreementDate(terms.DeliveryDeadline)
	today := tx.NowFunc().In(agreementTimeZone).Format("2006-01-02")
	if startErr != nil || endErr != nil || end.Before(start) || terms.StartDate < details.ApplyDeadline ||
		(terms.StartDate != state.Terms.StartDate && terms.StartDate < today) ||
		terms.AmountToman <= 0 || !terms.ReleaseMode.Valid() || !validWorkText(details.ExpectedOutput, 1, 5000) ||
		!validWorkText(details.DeliveryFormat, 0, 1000) {
		return domainerrors.ErrInvalidJobApplication
	}
	for _, version := range input.Versions {
		if len(input.Versions) > 1 && !validWorkText(version.AcceptanceCriteria, 1, 5000) {
			return domainerrors.ErrInvalidJobApplication
		}
	}
	latest := state.DeliveryPlans[len(state.DeliveryPlans)-1]
	if !slices.Equal(latest.Versions, input.Versions) {
		details.Versions = input.Versions
	}
	detailsJSON, err := json.Marshal(details)
	if err != nil {
		return err
	}
	if len(flow.PostingPlanBase) == 0 {
		flow.PostingPlanBase = slices.Clone(row.Terms)
	}
	state.Terms, state.ExpectedOutput, state.DeliveryFormat = &terms, details.ExpectedOutput, details.DeliveryFormat
	row.Terms, row.AmountToman, row.StartsAt, row.EndsAt = detailsJSON, terms.AmountToman, start, &end
	return nil
}

// The funding transaction holds the posting lock. Merge only the fields changed
// in the negotiation into the current public record.
func publishAgreedWorkPlan(tx *gorm.DB, row *models.WorkAgreementRow, base json.RawMessage) error {
	if len(base) == 0 {
		return nil
	}
	var original, agreed map[string]json.RawMessage
	if err := json.Unmarshal(base, &original); err != nil {
		return err
	}
	if err := json.Unmarshal(row.Terms, &agreed); err != nil {
		return err
	}
	changes := make(map[string]json.RawMessage)
	for _, field := range []string{
		"budget_toman", "start_date", "delivery_deadline", "release_mode",
		"expected_output", "delivery_format", "versions",
	} {
		if !bytes.Equal(original[field], agreed[field]) {
			changes[field] = agreed[field]
		}
	}
	if len(changes) == 0 {
		return nil
	}
	var posting models.JobPostingModel
	if err := tx.Select("details").Take(&posting, row.JobPostingID).Error; err != nil {
		return err
	}
	var current map[string]json.RawMessage
	if err := json.Unmarshal(posting.Details, &current); err != nil {
		return err
	}
	for field, value := range changes {
		if len(value) == 0 {
			delete(current, field)
		} else {
			current[field] = value
		}
	}
	details, err := json.Marshal(current)
	if err != nil {
		return err
	}
	return tx.Model(&models.JobPostingModel{}).Where("id = ?", row.JobPostingID).Update("details", details).Error
}
