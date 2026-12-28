package postgres

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func internshipField(version entities.AgreementVersion, key, stageID string) (json.RawMessage, error) {
	var source any
	switch {
	case stageID != "":
		switch key {
		case "title", "expected_output", "acceptance_criteria", "deadline", "requires_file", "payment_percent":
		default:
			return nil, domainerrors.ErrInvalidJobApplication
		}
		for _, stage := range version.Internship.Internship.Stages {
			if stage.ID == stageID {
				source = stage
				break
			}
		}
		if source == nil {
			return nil, domainerrors.ErrAgreementNotFound
		}
	case key == "title":
		return json.Marshal(version.Title)
	case key == "description":
		return json.Marshal(version.Terms.Description)
	case key == "agreement":
		return json.Marshal(struct {
			Title       string
			Description *string
			Details     *entities.JobPostingDetails
		}{version.Title, version.Terms.Description, version.Internship})
	case key == "category" || key == "skills" || key == "skill_level" || key == "work_mode" ||
		key == "minimum_age" || key == "maximum_age" || key == "apply_deadline" || key == "agreed_hours":
		source = version.Internship
	default:
		switch key {
		case "learning_outcomes", "responsibilities", "prerequisites", "delivery_format", "start_date", "duration_months",
			"hours_per_week", "total_stipend_toman", "payment_mode", "delivery_mode", "stages", "onsite", "issues_certificate", "age_range":
			source = version.Internship.Internship
		default:
			return nil, domainerrors.ErrInvalidJobApplication
		}
	}
	raw, err := json.Marshal(source)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	if value := fields[key]; value != nil {
		return value, nil
	}
	return json.RawMessage("null"), nil
}

func appendInternshipComment(row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, actor entities.AgreementActor, input entities.InternshipCommentInput, now time.Time) (*entities.InternshipComment, error) {
	version := internshipAgreementVersion(flow)
	if version == nil {
		return nil, domainerrors.ErrAgreementNotFound
	}
	if input.VersionID != version.ID || !now.Before(row.Entity().ActivationCutoff()) {
		return nil, domainerrors.ErrAgreementConflict
	}
	input.Reason, input.Proposal = strings.TrimSpace(input.Reason), strings.TrimSpace(input.Proposal)
	if input.Reason == "" {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	open := 0
	for _, comment := range flow.InternshipComments {
		if comment.Resolution == nil && comment.VersionID == input.VersionID {
			open++
		}
	}
	if open >= 100 {
		return nil, domainerrors.ErrAgreementConflict
	}
	value, err := internshipField(*version, input.FieldKey, input.StageID)
	if err != nil {
		return nil, err
	}
	comment := entities.InternshipComment{
		ID: uint64(len(flow.InternshipComments) + 1), InternshipCommentInput: input, PreviousValue: value,
		AuthorRole: actor.Role, AuthorID: actor.ID, CreatedAt: now,
	}
	flow.InternshipComments = append(flow.InternshipComments, comment)
	return &comment, nil
}

func commentInternshipAgreement(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.InternshipCommentInput) (*entities.InternshipComment, error) {
	if actor.Role != enums.RoleJobSeeker {
		return nil, domainerrors.ErrAgreementNotFound
	}
	now := tx.NowFunc()
	if row.Status != entities.AwaitingInternshipRevisions && (row.Status != entities.AwaitingSeekerApproval || !now.Before(seekerCutoff(row))) {
		return nil, domainerrors.ErrAgreementConflict
	}
	comment, err := appendInternshipComment(row, flow, actor, input, now)
	if err != nil {
		return nil, err
	}
	row.Status = entities.AwaitingInternshipRevisions
	return comment, tx.Save(row).Error
}

func reviseInternshipAgreement(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.InternshipRevisionInput) (*entities.WorkAgreement, error) {
	previous := internshipAgreementVersion(flow)
	if previous == nil || !employerActor(actor) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	now := tx.NowFunc()
	if row.Status != entities.AwaitingInternshipRevisions || input.VersionID != previous.ID || !now.Before(row.Entity().ActivationCutoff()) {
		return nil, domainerrors.ErrAgreementConflict
	}
	if input.Details.Internship.Capacity != previous.Internship.Internship.Capacity {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	start, err := agreementDate(input.Details.Internship.StartDate)
	if err != nil {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	end, err := agreementDate(input.Details.Internship.EndDate)
	if err != nil || end.Before(start) {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	raw, err := json.Marshal(input.Details)
	if err != nil {
		return nil, err
	}
	row.Terms, row.Title, row.Description = raw, input.Title, input.Description
	row.StartsAt, row.EndsAt = start, &end
	row.AmountToman, row.PaymentMode = input.Details.Internship.TotalStipendToman, input.Details.Internship.PaymentMode
	cutoff := row.Entity().ActivationCutoff()
	if !now.Before(cutoff) {
		return nil, domainerrors.ErrAgreementStartDate
	}
	terms, err := agreementTerms(row)
	if err != nil {
		return nil, err
	}
	version := entities.AgreementVersion{ID: previous.ID + 1, Title: input.Title, Internship: input.Details, Terms: terms, CreatedAt: now}
	resolutions := make(map[uint64]entities.InternshipCommentResolution, len(input.Resolutions))
	for _, resolution := range input.Resolutions {
		if _, duplicate := resolutions[resolution.ID]; duplicate {
			return nil, domainerrors.ErrInvalidJobApplication
		}
		resolutions[resolution.ID] = resolution
	}
	for index := range flow.InternshipComments {
		comment := &flow.InternshipComments[index]
		if comment.VersionID != previous.ID || comment.Resolution != nil {
			continue
		}
		resolution, found := resolutions[comment.ID]
		if !found {
			return nil, domainerrors.ErrAgreementConflict
		}
		resolution.Reason = strings.TrimSpace(resolution.Reason)
		switch resolution.Decision {
		case "amended":
			updated, err := internshipField(version, comment.FieldKey, comment.StageID)
			if err != nil && err != domainerrors.ErrAgreementNotFound {
				return nil, err
			}
			if bytes.Equal(updated, comment.PreviousValue) {
				return nil, domainerrors.ErrInvalidJobApplication
			}
		case "rejected":
			if resolution.Reason == "" {
				return nil, domainerrors.ErrInvalidJobApplication
			}
		default:
			return nil, domainerrors.ErrInvalidJobApplication
		}
		comment.Resolution, comment.ResolvedAt = &resolution, &now
		delete(resolutions, resolution.ID)
	}
	if len(resolutions) != 0 {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	row.Status, row.Reason, row.ActiveVersionID = entities.AwaitingSeekerApproval, "", version.ID
	row.ParentID, row.ParentDecisionDeadline = nil, nil
	row.SeekerDecisionDeadline = agreementDeadline(now, cutoff)
	flow.Versions = append(flow.Versions, version)
	if err := tx.Save(row).Error; err != nil {
		return nil, err
	}
	view := row.Entity()
	view.Workflow = flow
	view.AllowedActions = allowedAgreementActions(actor, row, flow, now)
	return view, nil
}

func canWithdrawInternship(status entities.WorkAgreementStatus) bool {
	switch status {
	case entities.AwaitingSeekerApproval, entities.AwaitingParentApproval, entities.AwaitingInternshipRevisions, entities.AwaitingInternshipSignatures:
		return true
	default:
		return false
	}
}

func withdrawInternshipAgreement(tx *gorm.DB, actor entities.AgreementActor, row *models.WorkAgreementRow, flow *entities.AgreementWorkflow, input entities.AgreementReasonInput) (*entities.WorkAgreement, error) {
	if internshipAgreementVersion(flow) == nil || !agreementParty(actor) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	status := entities.AgreementSeekerCancelled
	if employerActor(actor) {
		status = entities.AgreementCancelled
	}
	if row.Status == status && row.Reason == reason {
		return row.Entity(), nil
	}
	now := tx.NowFunc()
	if !canWithdrawInternship(row.Entity().At(now).Status) {
		return nil, domainerrors.ErrAgreementConflict
	}
	row.Reason = reason
	return row.Entity(), closeAgreement(tx, row, status, now)
}
