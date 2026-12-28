package service

import (
	"errors"
	"testing"
	"time"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/exceptions"
	"zedlancer/backend/internal/domain/valueobjects"
)

func TestInternshipPlanMatchesWizard(t *testing.T) {
	start, err := (valueobjects.JalaliDate{Year: 1405, Month: 10, Day: 7}).Gregorian()
	if err != nil {
		t.Fatal(err)
	}
	end, err := (valueobjects.JalaliDate{Year: 1405, Month: 12, Day: 7}).Gregorian()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name         string
		deliveryMode string
		paymentMode  entities.InternshipPaymentMode
		amount       int64
		stages       []int
		expected     []int
		errorField   string
	}{
		{"unpaid final", "final_only", entities.InternshipUnpaid, 0, nil, []int{0}, ""},
		{"paid final", "final_only", entities.InternshipEnd, 12000000, nil, []int{100}, ""},
		{"staged paid at end with implicit shares", "staged", entities.InternshipEnd, 12000000, []int{0, 0, 0}, []int{34, 33, 33}, ""},
		{"staged paid at end with explicit shares", "staged", entities.InternshipEnd, 12000000, []int{20, 30, 50}, []int{20, 30, 50}, ""},
		{"staged installments", "staged", entities.InternshipPerStage, 12000000, []int{57, 43}, []int{57, 43}, ""},
		{"invalid share", "staged", entities.InternshipPerStage, 12000000, []int{57, 42}, nil, "payment_percent"},
		{"unpaid with share", "staged", entities.InternshipUnpaid, 0, []int{57, 43}, nil, "payment_percent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			terms := &entities.InternshipTerms{
				Capacity: 3, StartDate: start.Format(time.DateOnly), DurationMonths: 2,
				DeliveryMode: tc.deliveryMode, PaymentMode: tc.paymentMode, TotalStipendToman: tc.amount,
			}
			for index, share := range tc.stages {
				terms.Stages = append(terms.Stages, entities.InternshipStage{
					ID: "stage-" + string(rune('a'+index)), Title: "Stage", Deadline: start.AddDate(0, 0, index).Format(time.DateOnly),
					PaymentPercent: share, ExpectedOutput: "Write a report", AcceptanceCriteria: "Include the results",
				})
			}
			err := validateInternshipPlan(&entities.JobPostingDetails{WorkMode: "online", Internship: terms}, start)
			if tc.errorField != "" {
				var field *exceptions.InternshipFieldError
				if !errors.As(err, &field) || field.FieldKey != tc.errorField {
					t.Fatalf("want error on %s, got %v", tc.errorField, err)
				}
				return
			}
			if err != nil || terms.EndDate != end.Format(time.DateOnly) || len(terms.Stages) != len(tc.expected) {
				t.Fatalf("unexpected plan: %+v, %v", terms, err)
			}
			for index, want := range tc.expected {
				if terms.Stages[index].PaymentPercent != want {
					t.Fatalf("stage %d share = %d, want %d", index+1, terms.Stages[index].PaymentPercent, want)
				}
			}
		})
	}
}
