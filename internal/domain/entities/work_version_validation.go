package entities

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
	"zedlancer/backend/internal/domain/exceptions"
)

func (d JobPostingDetails) HasPostingPlan() bool {
	return d.OpportunityType == WorkPosting && strings.TrimSpace(d.ExpectedOutput) != ""
}

// ValidateWorkVersions reports indexed field errors. Empty bounds skip project-window checks.
func ValidateWorkVersions(versions []WorkVersionInput, startDate, deadline string) *exceptions.ValidationErrors {
	issues := exceptions.NewValidationErrors()
	total := 0
	invalidShare := false
	previous := startDate
	for i, version := range versions {
		field := fmt.Sprintf("versions[%d].", i)
		if !validVersionText(version.Title, 1, 200) {
			issues.AddError(field+"title", "postingVersionTitle")
		}
		if !validVersionText(version.Description, 1, 5000) {
			issues.AddError(field+"description", "postingVersionDescription")
		}
		if !validVersionText(version.AcceptanceCriteria, 0, 5000) {
			issues.AddError(field+"acceptance_criteria", "postingVersionCriteria")
		}
		if _, err := time.Parse(time.DateOnly, version.DeliveryDate); err != nil {
			issues.AddError(field+"delivery_date", "postingDate")
		} else if version.DeliveryDate < previous || (deadline != "" && version.DeliveryDate > deadline) {
			issues.AddError(field+"delivery_date", "postingVersionDateOrder")
		} else {
			previous = version.DeliveryDate
		}
		if version.PaymentPercent < 0 || version.PaymentPercent > 100 {
			issues.AddError(field+"payment_percent", "postingVersionShare")
			invalidShare = true
		} else {
			total += version.PaymentPercent
		}
	}
	if !invalidShare && total != 100 {
		issues.AddError("versions", "postingVersionShareTotal")
	}
	if len(issues.FieldErrors) > 0 {
		return issues
	}
	return nil
}

func validVersionText(text string, min, max int) bool {
	length := utf8.RuneCountInString(strings.TrimSpace(text))
	return length >= min && length <= max && !strings.ContainsRune(text, 0)
}
