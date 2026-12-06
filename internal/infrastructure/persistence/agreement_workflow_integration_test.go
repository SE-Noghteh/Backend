package persistence_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func checkFundedAgreementWorkflow(t *testing.T, router http.Handler, call agreementTestCall, gateway *testWorkGateway, id uint64, amount int64, employer, seeker, admin string) {
	t.Helper()
	shared := fmt.Sprintf("/v1/contracts/%d", id)
	employerPath := fmt.Sprintf("/v1/employer/contracts/%d", id)
	seekerPath := fmt.Sprintf("/v1/job-seekers/contracts/%d", id)
	settlement := fmt.Sprintf("/v1/admin/contracts/%d/settlement", id)
	comment := "Update expected outputs"
	var change entities.AgreementChangeRequest
	call("POST", shared+"/change-requests", fmt.Sprintf(`{"version_id":1,"terms":{"description":%q}}`, comment), employer, 201, &change)
	decision := fmt.Sprintf("%s/change-requests/%d/decision", shared, change.ID)
	call("PUT", decision, `{"decision":"approve"}`, employer, 404, nil)
	call("PUT", decision, `{"decision":"approve"}`, seeker, 200, &change)
	if change.Status != "approved" || change.PreviousTerms.Description == nil || *change.PreviousTerms.Description == comment {
		t.Fatalf("change did not preserve the old version: %+v", change)
	}
	var versions []entities.AgreementVersion
	call("GET", shared+"/versions", "", seeker, 200, &versions)
	if len(versions) != 2 || *versions[1].Terms.Description != comment {
		t.Fatalf("unexpected versions: %+v", versions)
	}
	// Funding an increase and recording a refund both change the version and escrow together.
	call("POST", shared+"/change-requests", fmt.Sprintf(`{"version_id":2,"terms":{"amount_toman":%d}}`, amount+1000), employer, 201, &change)
	decision = fmt.Sprintf("%s/change-requests/%d/decision", shared, change.ID)
	call("PUT", decision, `{"decision":"approve"}`, seeker, 200, &change)
	if change.Status != "awaiting_funding" {
		t.Fatalf("unfunded increase: %+v", change)
	}
	gateway.offline = false
	checkoutPath := fmt.Sprintf("%s/change-requests/%d/payments", employerPath, change.ID)
	request, response := newAgreementPaymentRequest(checkoutPath, employer, "fund-change")
	router.ServeHTTP(response, request)
	var payment entities.WorkPayment
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &payment) != nil || payment.AmountToman != 1000 {
		t.Fatalf("change checkout: %d %s", response.Code, response.Body)
	}
	gateway.result = ports.VerifiedWorkPayment{Status: "paid", AmountToman: 1000, PaidAt: time.Now().Add(-time.Second), Reference: "change-" + payment.ID}
	call("POST", "/v1/payments/callback/gateway", fmt.Sprintf(`{"payment_id":%q}`, payment.ID), "", 200, nil)
	var adjusted entities.WorkAgreement
	call("GET", shared, "", seeker, 200, &adjusted)
	if adjusted.ActiveVersionID != 3 || adjusted.AmountToman != amount+1000 || adjusted.HeldAmountToman != amount+1000 {
		t.Fatalf("funded change: %+v", adjusted)
	}
	call("POST", shared+"/change-requests", fmt.Sprintf(`{"version_id":3,"terms":{"amount_toman":%d}}`, amount), seeker, 201, &change)
	decision = fmt.Sprintf("%s/change-requests/%d/decision", shared, change.ID)
	call("PUT", decision, `{"decision":"approve"}`, employer, 200, &change)
	if change.Status != "awaiting_refund" {
		t.Fatalf("unrefunded decrease: %+v", change)
	}
	call("POST", settlement, fmt.Sprintf(`{"status":"completed","reference":"refund-%d","change_request_id":%d,"employer_amount_toman":1000}`, id, change.ID), admin, 200, nil)
	call("GET", shared, "", seeker, 200, &adjusted)
	if adjusted.ActiveVersionID != 4 || adjusted.AmountToman != amount || adjusted.HeldAmountToman != amount {
		t.Fatalf("refunded change: %+v", adjusted)
	}

	call("POST", shared+"/reports", `{"subject":"Delay","description":"Discuss delivery times"}`, employer, 201, nil)
	call("POST", seekerPath+"/deliveries", `{"description":"First delivery","links":["https://example.com/first"]}`, employer, 401, nil)
	var first, second entities.AgreementDelivery
	call("POST", seekerPath+"/deliveries", `{"description":"First delivery","links":["https://example.com/first"]}`, seeker, 201, &first)
	firstDecision := fmt.Sprintf("%s/deliveries/%d/decision", employerPath, first.ID)
	call("PUT", firstDecision, `{"decision":"request_revision","comment":"Fix cropping"}`, employer, 400, nil)
	soon := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	call("PUT", firstDecision, fmt.Sprintf(`{"decision":"request_revision","comment":"Fix cropping","revision_deadline":%q}`, soon), employer, 200, &first)
	if first.RevisionDeadline == nil {
		t.Fatalf("revision deadline was not recorded: %+v", first)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("delivery", `{"description":"Second version"}`); err != nil {
		t.Fatal(err)
	}
	file, err := writer.CreateFormFile("attachments", "result.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("%PDF-1.7\nDelivery")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request = httptest.NewRequest(http.MethodPost, seekerPath+"/deliveries", &body)
	request.Header.Set("Authorization", seeker)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 201 || json.Unmarshal(response.Body.Bytes(), &second) != nil ||
		len(second.Attachments) != 1 || strings.Contains(response.Body.String(), "contracts/") {
		t.Fatalf("delivery attachment: %d %s", response.Code, response.Body)
	}
	attachment := fmt.Sprintf("%s/deliveries/%d/attachments/%d", shared, second.ID, second.Attachments[0].ID)
	call("GET", attachment, "", employer, 200, nil)
	call("GET", attachment, "", "", 401, nil)
	call("PUT", firstDecision, `{"decision":"approve"}`, employer, 409, nil)
	call("PUT", fmt.Sprintf("%s/deliveries/%d/decision", employerPath, second.ID), `{"decision":"reject","comment":"Incorrect content"}`, employer, 200, nil)
	var dispute entities.AgreementDispute
	call("GET", shared+"/disputes", "", seeker, 200, &dispute)
	if dispute.Status != "under_review" || dispute.DeliveryID != second.ID {
		t.Fatalf("dispute: %+v", dispute)
	}
	disputePath := fmt.Sprintf("/v1/admin/disputes/%d/decision", dispute.ID)
	call("POST", settlement, fmt.Sprintf(`{"status":"completed","reference":"premature","seeker_amount_toman":%d}`, amount), admin, 409, nil)
	call("PUT", disputePath, fmt.Sprintf(`{"decision":"approve","seeker_amount_toman":%d}`, amount), admin, 200, nil)
	call("POST", shared+"/ratings", `{"score":5}`, seeker, 409, nil)
	call("POST", settlement, fmt.Sprintf(`{"status":"failed","seeker_amount_toman":%d}`, amount), admin, 200, nil)
	settleBody := fmt.Sprintf(`{"status":"completed","reference":"payout-%d","seeker_amount_toman":%d}`, id, amount)
	call("POST", settlement, settleBody, admin, 200, nil)
	call("POST", settlement, settleBody, admin, 200, nil)
	call("POST", shared+"/ratings", `{"score":5}`, seeker, 201, nil)
	call("POST", shared+"/ratings", `{"score":5}`, seeker, 409, nil)
	call("POST", shared+"/ratings", `{"score":4}`, employer, 201, nil)
	var ratings []entities.AgreementRating
	call("GET", shared+"/ratings", "", employer, 200, &ratings)
	var agreement entities.WorkAgreement
	call("GET", shared, "", seeker, 200, &agreement)
	if len(ratings) != 2 || agreement.Status != entities.AgreementCompleted || agreement.HeldAmountToman != 0 {
		t.Fatalf("completed agreement: %+v, ratings: %+v", agreement, ratings)
	}
}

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
				call("POST", fmt.Sprintf("/v1/admin/contracts/%d/settlement", agreement.ID),
					fmt.Sprintf(`{"status":"completed","reference":"end-payout-%d","installment_id":%d,"seeker_amount_toman":300000}`, agreement.ID, item.ID), admin, 200, nil)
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
