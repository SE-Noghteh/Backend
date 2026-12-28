package service

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
)

func validateWorkPostingFields(in usecase.SaveJobPosting, apply time.Time, issues *domainerrors.JobPostingValidationError) {
	d := in.Details
	if strings.TrimSpace(in.Description) == "" {
		issues.AddError("description", "postingDescription")
	}
	if d.Internship != nil {
		issues.AddError("details.internship", "expectedWorkPosting")
	}
	start, startErr := time.Parse(time.DateOnly, d.StartDate)
	if startErr != nil {
		issues.AddError("details.start_date", "postingDate")
	} else if !apply.IsZero() && start.Before(apply) {
		issues.AddError("details.start_date", "postingStartOrder")
	}
	deadline, deadlineErr := time.Parse(time.DateOnly, d.DeliveryDeadline)
	if deadlineErr != nil {
		issues.AddError("details.delivery_deadline", "postingDate")
	} else if startErr == nil && deadline.Before(start) {
		issues.AddError("details.delivery_deadline", "postingDeadlineOrder")
	}
	if !d.ReleaseMode.Valid() {
		issues.AddError("details.release_mode", "postingReleaseMode")
	}
	if d.BudgetToman <= 0 {
		issues.AddError("details.budget_toman", "postingBudget")
	}
	if utf8.RuneCountInString(d.ExpectedOutput) > 5000 || strings.ContainsRune(d.ExpectedOutput, 0) {
		issues.AddError("details.expected_output", "postingExpectedOutput")
	}
	if utf8.RuneCountInString(d.DeliveryFormat) > 1000 || strings.ContainsRune(d.DeliveryFormat, 0) {
		issues.AddError("details.delivery_format", "postingDeliveryFormat")
	}
	if len(d.Versions) > 0 {
		var startDate, endDate string
		if startErr == nil && deadlineErr == nil && !deadline.Before(start) {
			startDate, endDate = d.StartDate, d.DeliveryDeadline
		}
		if versionIssues := entities.ValidateWorkVersions(d.Versions, startDate, endDate); versionIssues != nil {
			for _, issue := range versionIssues.FieldErrors {
				issues.AddError("details."+issue.Field, issue.Tag)
			}
		}
		for i, version := range d.Versions {
			if strings.TrimSpace(version.AcceptanceCriteria) == "" {
				issues.AddError(fmt.Sprintf("details.versions[%d].acceptance_criteria", i), "postingVersionCriteria")
			}
		}
	}
	if d.DurationDays < 0 {
		issues.AddError("details.duration_days", "postingDuration")
	}
	validateLegacyWorkPostingList("details.deliverables", d.Deliverables, issues)
	validateLegacyWorkPostingList("details.delivery_formats", d.DeliveryFormats, issues)
}

func validateLegacyWorkPostingList(field string, values []string, issues *domainerrors.JobPostingValidationError) {
	if len(values) > 30 {
		issues.AddError(field, "postingSkillsCount")
	}
	for i, value := range values {
		if strings.TrimSpace(value) == "" || utf8.RuneCountInString(value) > 200 {
			issues.AddError(fmt.Sprintf("%s[%d]", field, i), "postingListItem")
		}
	}
}
