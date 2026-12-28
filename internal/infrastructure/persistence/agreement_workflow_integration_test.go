package persistence_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

type agreementTestCall func(method, path, body, auth string, status int, out any)

func checkInternshipAgreementWorkflow(t *testing.T, tx *gorm.DB, router http.Handler, call agreementTestCall, gateway *testWorkGateway, employerID uint64, employer, seeker, admin string) {
	t.Helper()
	now := time.Now()
	gateway.offline = false
	for _, mode := range []entities.InternshipPaymentMode{entities.InternshipUnpaid, entities.InternshipFundedMonthly, entities.InternshipEnd, entities.InternshipMonthly, entities.InternshipUpfront} {
		details := entities.JobPostingDetails{OpportunityType: entities.InternshipPosting, ApplyDeadline: now.AddDate(0, 0, 2).Format(time.DateOnly),
			Internship: &entities.InternshipTerms{PaymentMode: mode, StartDate: now.AddDate(0, 0, 4).Format(time.DateOnly), DurationMonths: 3}}
		if mode != entities.InternshipUnpaid {
			details.Internship.HasMonthlyStipend, details.Internship.MonthlyStipendToman = true, 100000
		}
		raw, err := json.Marshal(details)
		if err != nil {
			t.Fatal(err)
		}
		posting := models.JobPostingModel{Title: "Internship", EmployerID: employerID, Details: raw, Status: "published"}
		if err := tx.Create(&posting).Error; err != nil {
			t.Fatal(err)
		}
		var application entities.JobApplication
		call("POST", fmt.Sprintf("/v1/job-seekers/opportunities/%d/applications", posting.ID), "", seeker, 201, &application)
		call("PUT", fmt.Sprintf("/v1/employer/applications/%d/decision", application.ID), `{"decision":"approve"}`, employer, 200, &application)
		if application.ContractID == 0 {
			t.Fatal("internship approval did not create an agreement")
		}
		var agreement entities.WorkAgreement
		call("PUT", fmt.Sprintf("/v1/job-seekers/contracts/%d/decision", application.ContractID), `{"decision":"approve"}`, seeker, 200, &agreement)
		shared := fmt.Sprintf("/v1/contracts/%d", agreement.ID)
		var schedule entities.AgreementPaymentSchedule
		call("GET", shared+"/payment-schedule", "", seeker, 200, &schedule)
		want := 3
		switch mode {
		case entities.InternshipUnpaid:
			want = 0
		case entities.InternshipUpfront, entities.InternshipEnd:
			want = 1
		}
		if len(schedule.Installments) != want || schedule.Mode != mode {
			t.Fatalf("mode %s returned unexpected schedule: %+v", mode, schedule)
		}
		if mode == entities.InternshipUnpaid || mode == entities.InternshipEnd {
			if agreement.Status != entities.AgreementScheduled {
				t.Fatalf("mode %s requires payment before start", mode)
			}
			var public entities.PublishedOpportunity
			call("GET", fmt.Sprintf("/v1/opportunities/%d", posting.ID), "", "", 200, &public)
			if public.AcceptingApplications {
				t.Fatalf("internship posting %d still accepts applications", posting.ID)
			}
			if err := tx.Model(&models.WorkAgreementRow{}).Where("id = ?", agreement.ID).
				Updates(map[string]any{"starts_at": now.Add(-48 * time.Hour), "ends_at": now.Add(-time.Hour)}).Error; err != nil {
				t.Fatal(err)
			}
			var delivery entities.AgreementDelivery
			call("POST", fmt.Sprintf("/v1/job-seekers/contracts/%d/deliveries", agreement.ID), `{"description":"Internship final report"}`, seeker, 201, &delivery)
			call("PUT", fmt.Sprintf("/v1/employer/contracts/%d/deliveries/%d/decision", agreement.ID, delivery.ID), `{"decision":"approve"}`, employer, 200, nil)
			if mode == entities.InternshipEnd {
				item := schedule.Installments[0]
				if err := tx.Model(&models.AgreementInstallmentRow{}).Where("id = ?", item.ID).
					Updates(map[string]any{"due_at": now.Add(-time.Hour), "payout_due_at": now.Add(-time.Hour)}).Error; err != nil {
					t.Fatal(err)
				}
				path := fmt.Sprintf("/v1/employer/contracts/%d/installments/%d/payments", agreement.ID, item.ID)
				request, response := newAgreementPaymentRequest(path, employer, "end-payment")
				router.ServeHTTP(response, request)
				var payment entities.WorkPayment
				if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &payment) != nil {
					t.Fatalf("end payment: %d %s", response.Code, response.Body)
				}
				gateway.result = ports.VerifiedWorkPayment{Status: "paid", AmountToman: 300000, PaidAt: time.Now().Add(-time.Second), Reference: "end-" + payment.ID}
				call("POST", "/v1/payments/callback/gateway", fmt.Sprintf(`{"payment_id":%q}`, payment.ID), "", 200, nil)
				var before, after entities.SeekerFinanceSummary
				call("GET", "/v1/job-seekers/finance/summary", "", seeker, 200, &before)
				if before.PendingSettlementToman != 300000 {
					t.Fatalf("earned internship escrow is missing from pending settlement: %+v", before)
				}
				settlementPath := fmt.Sprintf("/v1/admin/contracts/%d/settlement", agreement.ID)
				body := fmt.Sprintf(`{"status":"completed","destination":"wallet","reference":"end-payout-%d","installment_id":%d,"seeker_amount_toman":300000}`, agreement.ID, item.ID)
				call("POST", settlementPath, body, admin, 200, nil)
				call("POST", settlementPath, body, admin, 200, nil)
				call("GET", "/v1/job-seekers/finance/summary", "", seeker, 200, &after)
				if after.AvailableToWithdrawToman-before.AvailableToWithdrawToman != 300000 || after.PendingSettlementToman != 0 {
					t.Fatalf("approved internship stipend did not credit the wallet exactly once: before %+v after %+v", before, after)
				}
			}
			call("GET", shared, "", seeker, 200, &agreement)
			if agreement.Status != entities.AgreementCompleted || agreement.HeldAmountToman != 0 {
				t.Fatalf("internship %s did not complete: %+v", mode, agreement)
			}
			continue
		}
		path := fmt.Sprintf("/v1/employer/contracts/%d/installments/%d/payments", agreement.ID, schedule.Installments[0].ID)
		req, result := newAgreementPaymentRequest(path, employer, "internship-first")
		router.ServeHTTP(result, req)
		var payment entities.WorkPayment
		if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &payment) != nil {
			t.Fatalf("installment checkout: %d %s", result.Code, result.Body)
		}
		wantAmount := int64(100000)
		if mode == entities.InternshipFundedMonthly || mode == entities.InternshipUpfront {
			wantAmount = 300000
		}
		if payment.AmountToman != wantAmount {
			t.Fatalf("mode %s: expected %d, received %+v", mode, wantAmount, payment)
		}
		gateway.result = ports.VerifiedWorkPayment{Status: "paid", AmountToman: wantAmount, PaidAt: time.Now().Add(-time.Second), Reference: "internship-" + payment.ID}
		call("POST", "/v1/payments/callback/gateway", fmt.Sprintf(`{"payment_id":%q}`, payment.ID), "", 200, nil)
		call("GET", shared, "", employer, 200, &agreement)
		if agreement.Status != entities.AgreementScheduled || agreement.PaymentSchedule == nil || agreement.PaymentSchedule.FundedToman != wantAmount {
			t.Fatalf("funded internship %s: %+v", mode, agreement)
		}
	}
}

func newAgreementPaymentRequest(path, employer, key string) (*http.Request, *httptest.ResponseRecorder) {
	request := httptest.NewRequest(http.MethodPost, path, nil)
	request.Header.Set("Authorization", employer)
	request.Header.Set("Idempotency-Key", key)
	return request, httptest.NewRecorder()
}
