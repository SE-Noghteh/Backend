package service

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/exceptions"
	"zedlancer/backend/internal/domain/valueobjects"
)

var internshipStageID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func validateInternshipPlan(details *entities.JobPostingDetails, start time.Time) error {
	invalid := func(field, message string) error {
		return &exceptions.InternshipFieldError{FieldKey: field, Reason: message}
	}
	invalidStage := func(field, stage, message string) error {
		return &exceptions.InternshipFieldError{FieldKey: field, StageID: stage, Reason: message}
	}
	terms := details.Internship
	if terms.Capacity <= 0 {
		return invalid("capacity", "internship.capacity must be positive")
	}
	if terms.HasMonthlyStipend || terms.MonthlyStipendToman != 0 {
		return invalid("total_stipend_toman", "use total_stipend_toman for this delivery plan")
	}
	switch terms.PaymentMode {
	case entities.InternshipUnpaid:
		if terms.TotalStipendToman != 0 {
			return invalid("total_stipend_toman", "unpaid internships must have zero total stipend")
		}
	case entities.InternshipEnd, entities.InternshipPerStage:
		if terms.TotalStipendToman <= 0 {
			return invalid("total_stipend_toman", "a paid internship requires a positive total stipend")
		}
	default:
		return invalid("payment_mode", "payment_mode must be unpaid, end or per_stage")
	}
	if details.WorkMode != "online" {
		if err := validateInternshipOnsite(terms.Onsite); err != nil {
			return err
		}
	} else if terms.Onsite != nil {
		return invalid("onsite", "online internships cannot include onsite attendance terms")
	}

	localStart, err := valueobjects.JalaliFromGregorian(start)
	if err != nil {
		return invalid("start_date", "start date is outside the supported Jalali calendar")
	}
	localEnd, err := localStart.AddMonths(terms.DurationMonths)
	if err != nil {
		return invalid("duration_months", "end date is outside the supported Jalali calendar")
	}
	gregorianEnd, err := localEnd.Gregorian()
	if err != nil {
		return invalid("duration_months", "end date is outside the supported Jalali calendar")
	}
	end := gregorianEnd.Format(time.DateOnly)
	terms.EndDate = end
	switch terms.DeliveryMode {
	case "final_only":
		if len(terms.Stages) > 1 || terms.PaymentMode == entities.InternshipPerStage {
			return invalid("delivery_mode", "final_only allows one stage and payment at the end or no stipend")
		}
		if len(terms.Stages) == 0 {
			terms.Stages = []entities.InternshipStage{{ID: "final", Title: "تحویل نهایی", Deadline: end}}
			if terms.TotalStipendToman > 0 {
				terms.Stages[0].PaymentPercent = 100
			}
		}
	case "staged":
		if len(terms.Stages) < 2 || len(terms.Stages) > 30 {
			return invalid("stages", "staged delivery requires 2 to 30 stages")
		}
	default:
		return invalid("delivery_mode", "delivery_mode must be final_only or staged")
	}
	if terms.PaymentMode == entities.InternshipEnd && !slices.ContainsFunc(terms.Stages, func(stage entities.InternshipStage) bool { return stage.PaymentPercent != 0 }) {
		for index := range terms.Stages {
			terms.Stages[index].PaymentPercent = 100 / len(terms.Stages)
			if index < 100%len(terms.Stages) {
				terms.Stages[index].PaymentPercent++
			}
		}
	}
	seen := make(map[string]bool, len(terms.Stages))
	previous := terms.StartDate
	percent := 0
	for index, stage := range terms.Stages {
		if !internshipStageID.MatchString(stage.ID) || seen[stage.ID] {
			return invalidStage("id", stage.ID, fmt.Sprintf("stage %d requires a unique stable id", index+1))
		}
		seen[stage.ID] = true
		if strings.TrimSpace(stage.Title) == "" || utf8.RuneCountInString(stage.Title) > 255 {
			return invalidStage("title", stage.ID, "stage title is required and must be at most 255 characters")
		}
		if terms.DeliveryMode == "staged" && terms.TotalStipendToman > 0 {
			if strings.TrimSpace(stage.ExpectedOutput) == "" {
				return invalidStage("expected_output", stage.ID, "paid stages require an expected output")
			}
			if strings.TrimSpace(stage.AcceptanceCriteria) == "" {
				return invalidStage("acceptance_criteria", stage.ID, "paid stages require acceptance criteria")
			}
		}
		if len(stage.ExpectedOutput) > 5000 || len(stage.AcceptanceCriteria) > 5000 {
			return invalidStage("expected_output", stage.ID, "stage descriptions must be at most 5000 bytes")
		}
		if _, err := time.Parse(time.DateOnly, stage.Deadline); err != nil || stage.Deadline < previous || stage.Deadline > end {
			return invalidStage("deadline", stage.ID, "stage deadline must be ordered and within the internship dates")
		}
		previous = stage.Deadline
		if stage.PaymentPercent < 0 || stage.PaymentPercent > 100 ||
			(terms.TotalStipendToman > 0) != (stage.PaymentPercent > 0) {
			return invalidStage("payment_percent", stage.ID, "stage requires a positive percentage for a paid internship and zero otherwise")
		}
		percent += stage.PaymentPercent
	}
	if terms.TotalStipendToman > 0 && percent != 100 {
		return invalid("payment_percent", "stage percentages must sum to 100")
	}
	if terms.PaymentMode == entities.InternshipPerStage {
		for _, stage := range terms.Stages {
			if terms.TotalStipendToman < int64((100+stage.PaymentPercent-1)/stage.PaymentPercent) {
				return invalid("total_stipend_toman", "total stipend must cover a whole toman for every stage")
			}
		}
	}
	return nil
}

func validateInternshipOnsite(onsite *entities.InternshipOnsiteTerms) error {
	invalid := func(field, message string) error {
		return &exceptions.InternshipFieldError{FieldKey: field, Reason: message}
	}
	if onsite == nil || len(onsite.AttendanceDays) == 0 || len(onsite.AttendanceDays) > 7 {
		return invalid("onsite", "onsite and hybrid internships require attendance details")
	}
	for _, value := range []string{onsite.SupervisorName, onsite.SupervisorWorkPhone, onsite.Address, onsite.AttendanceHours, onsite.TrainingPlan} {
		if strings.TrimSpace(value) == "" || len(value) > 5000 {
			return invalid("onsite", "onsite supervisor, work phone, address, hours and training plan are required")
		}
	}
	days := []string{"saturday", "sunday", "monday", "tuesday", "wednesday", "thursday", "friday"}
	seen := map[string]bool{}
	for _, day := range onsite.AttendanceDays {
		if !slices.Contains(days, day) || seen[day] {
			return invalid("attendance_days", "attendance_days must contain distinct weekday names")
		}
		seen[day] = true
	}
	return nil
}

func (s *EmployerJobPostingService) PreviewInternship(ctx context.Context, token string, input usecase.SaveJobPosting) (*usecase.InternshipPostingPreview, error) {
	if err := validateJobPosting(input); err != nil {
		return nil, err
	}
	quote, err := s.QuotePublication(ctx, token)
	if err != nil {
		return nil, err
	}
	if _, err := s.uow.Factory().JobPostingRepository().PublicationTime(ctx, input.Details.ApplyDeadline); err != nil {
		return nil, err
	}
	return &usecase.InternshipPostingPreview{
		Title: strings.TrimSpace(input.Title), Description: jobPostingDescription(input), Details: input.Details, Publication: quote,
	}, nil
}
