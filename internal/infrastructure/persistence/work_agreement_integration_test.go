package persistence_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
	"zedlancer/backend/internal/infrastructure/persistence/models"
	"zedlancer/backend/internal/infrastructure/security"
)

type testWorkGateway struct {
	offline  bool
	simulate bool
	amount   int64
	created  int
	result   ports.VerifiedWorkPayment
}

func (g *testWorkGateway) SimulationEnabled() bool { return g.simulate }

func (g *testWorkGateway) Create(_ context.Context, id string, amount int64, _ time.Time) (string, error) {
	g.amount = amount
	g.created++
	if g.offline {
		return "", errors.New("gateway unavailable")
	}
	return "https://checkout.example/" + id, nil
}

func (g *testWorkGateway) Verify(_ context.Context, _ string) (ports.VerifiedWorkPayment, error) {
	return g.result, nil
}

func checkWorkAgreementFlow(t *testing.T, tx *gorm.DB, router http.Handler, tokens *security.JWTManager, gateway *testWorkGateway, employerID uint64, admin string) {
	t.Helper()
	employerToken, err := tokens.IssueEmployerAccessToken(employerID, enums.RoleIndividualEmployer, 0)
	if err != nil {
		t.Fatal(err)
	}
	employer := "Bearer " + employerToken.Value
	now := time.Now()
	phone, _, err := fixtureIdentity()
	if err != nil {
		t.Fatal(err)
	}
	document := &valueobjects.StoredObject{Key: "parent-document"}
	parentRow := models.ParentModel{Phone: phone, FirstName: "Parent", LastName: "Test", Relationship: "guardian",
		IdentityDocument: document, ConsentVideo: document, PhoneVerifiedAt: now, ConsentAcceptedAt: now}
	if err := tx.Create(&parentRow).Error; err != nil {
		t.Fatal(err)
	}
	parentToken, err := tokens.IssueParentAccessToken(parentRow.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	parent := "Bearer " + parentToken.Value

	seeker := func(age int, parentID *uint64) string {
		t.Helper()
		phone, national, err := fixtureIdentity()
		if err != nil {
			t.Fatal(err)
		}
		birth, err := valueobjects.JalaliFromGregorian(now.AddDate(-age, -1, 0))
		if err != nil {
			t.Fatal(err)
		}
		row := models.JobSeekerModel{Phone: phone, NationalCode: national, FirstName: "Work", LastName: "Seeker",
			BirthDate: birth.String(), City: "تهران", Gender: "male", Interests: []enums.Interest{enums.InterestDesign},
			PhoneVerifiedAt: now, ParentID: parentID}
		if err := tx.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		token, err := tokens.IssueJobSeekerAccessToken(row.ID, 0)
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + token.Value
	}
	minor, adult, other := seeker(16, &parentRow.ID), seeker(19, nil), seeker(20, nil)
	startDate := now.AddDate(0, 0, 5).Format(time.DateOnly)
	details := entities.JobPostingDetails{OpportunityType: entities.WorkPosting, ApplyDeadline: startDate,
		StartDate: startDate, DeliveryDeadline: now.AddDate(0, 0, 10).Format(time.DateOnly),
		MinimumAge: 15, MaximumAge: 22, AcceptUnder18: true, RequiresParentApproval: true, BudgetToman: 125000}
	post := func() models.JobPostingModel {
		t.Helper()
		encoded, err := json.Marshal(details)
		if err != nil {
			t.Fatal(err)
		}
		row := models.JobPostingModel{EmployerID: employerID, Title: "Project", Details: encoded, Status: "published"}
		if err := tx.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		return row
	}
	posting := post()
	call := func(method, path, body, auth string, status int, out any) {
		t.Helper()
		resp := callAPI(router, method, path, body, auth)
		if resp.Code != status || (out != nil && json.Unmarshal(resp.Body.Bytes(), out) != nil) {
			t.Fatalf("%s %s: got %d expected %d: %s", method, path, resp.Code, status, resp.Body)
		}
	}
	apply := func(id uint64, auth string, status int) entities.JobApplication {
		t.Helper()
		var result entities.JobApplication
		call("POST", fmt.Sprintf("/v1/job-seekers/opportunities/%d/applications", id), "", auth, status, &result)
		return result
	}
	selectApplicant := func(id uint64, status int) entities.JobApplication {
		t.Helper()
		var result entities.JobApplication
		call("PUT", fmt.Sprintf("/v1/employer/applications/%d/decision", id), `{"decision":"approve"}`, employer, status, &result)
		return result
	}
	contract := func(id uint64, auth string, status entities.WorkAgreementStatus) entities.WorkAgreement {
		t.Helper()
		var result entities.WorkAgreement
		call("GET", fmt.Sprintf("/v1/contracts/%d", id), "", auth, 200, &result)
		if result.Status != status {
			t.Fatalf("got %s, expected %s", result.Status, status)
		}
		return result
	}
	change := func(group, kind string, id uint64, body, auth string, status int) {
		t.Helper()
		call("PUT", fmt.Sprintf("/v1/%s/%d/%s", group, id, kind), body, auth, status, nil)
	}
	apply(posting.ID, seeker(23, nil), 403)
	first, second := apply(posting.ID, minor, 201), apply(posting.ID, adult, 201)
	selected := selectApplicant(first.ID, 200)
	if selected.ContractID == 0 || selected.ContractStatus != entities.AwaitingSeekerApproval {
		t.Fatalf("selection: %+v", selected)
	}
	selectApplicant(second.ID, 409)
	third := apply(posting.ID, other, 201)
	waiting := apply(posting.ID, seeker(21, nil), 201)
	call("GET", fmt.Sprintf("/v1/contracts/%d", selected.ContractID), "", other, 404, nil)
	contract(selected.ContractID, minor, entities.AwaitingSeekerApproval)
	change("job-seekers/contracts", "decision", selected.ContractID, `{"decision":"approve"}`, minor, 200)
	contract(selected.ContractID, parent, entities.AwaitingParentApproval)
	var pending []entities.WorkAgreement
	call("GET", "/v1/parents/contract-approvals?status=pending", "", parent, 200, &pending)
	if len(pending) != 1 || pending[0].ID != selected.ContractID {
		t.Fatalf("parent queue: %+v", pending)
	}
	change("employer/contracts", "cancellation", selected.ContractID, "", employer, 409)
	change("parents/contract-approvals", "decision", selected.ContractID, `{"decision":"reject","reason":"Schedule"}`, parent, 200)
	contract(selected.ContractID, minor, entities.AgreementParentRejected)
	selected = selectApplicant(second.ID, 200)
	change("employer/contracts", "cancellation", selected.ContractID, "", employer, 200)
	contract(selected.ContractID, adult, entities.AgreementCancelled)
	selected = selectApplicant(third.ID, 200)
	change("job-seekers/contracts", "decision", selected.ContractID, `{"decision":"approve"}`, other, 200)
	contract(selected.ContractID, admin, entities.AwaitingEmployerPayment)

	pay := func(key string, want int) entities.WorkPayment {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/v1/employer/contracts/%d/payments", selected.ContractID), nil)
		req.Header.Set("Authorization", employer)
		req.Header.Set("Idempotency-Key", key)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		var payment entities.WorkPayment
		if resp.Code != want || json.Unmarshal(resp.Body.Bytes(), &payment) != nil {
			t.Fatalf("checkout: %d %s", resp.Code, resp.Body)
		}
		return payment
	}
	payment := pay("first-attempt", 200)
	if payment.ID == "" || payment.AmountToman != details.BudgetToman || gateway.amount != details.BudgetToman ||
		pay("first-attempt", 200).ID != payment.ID || gateway.created != 1 {
		t.Fatalf("idempotent checkout: %+v", payment)
	}
	pay("parallel-attempt", 409)
	callback := fmt.Sprintf(`{"payment_id":%q}`, payment.ID)
	gateway.result = ports.VerifiedWorkPayment{Status: "failed"}
	call("POST", "/v1/payments/callback/gateway", callback, "", 200, nil)
	payment = pay("second-attempt", 200)
	gateway.result = ports.VerifiedWorkPayment{Status: "paid", AmountToman: details.BudgetToman, PaidAt: time.Now().Add(-time.Second), Reference: "test-payment-" + payment.ID}
	callback = fmt.Sprintf(`{"payment_id":%q}`, payment.ID)
	for range 2 {
		call("POST", "/v1/payments/callback/gateway", callback, "", 200, nil)
	}
	var closed entities.JobApplication
	if err := tx.Table("job_applications").Take(&closed, waiting.ID).Error; err != nil ||
		closed.Status != entities.JobApplicationClosed || closed.ClosedReason != "posting_filled" {
		t.Fatalf("remaining application was not closed: %+v (%v)", closed, err)
	}
	funded := contract(selected.ContractID, employer, entities.AgreementScheduled)
	if funded.HeldAmountToman != details.BudgetToman || funded.PaymentStatus != entities.PaymentHeld {
		t.Fatalf("funding: %+v", funded)
	}
	apply(posting.ID, seeker(21, nil), 409)
	var public entities.PublishedOpportunity
	call("GET", fmt.Sprintf("/v1/opportunities/%d", posting.ID), "", "", 200, &public)
	if public.AcceptingApplications || public.Status != "closed" {
		t.Fatalf("funded posting remained open: %+v", public)
	}
	if err := tx.Model(&models.WorkAgreementRow{}).Where("id = ?", funded.ID).Update("starts_at", now.Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	contract(selected.ContractID, other, entities.AgreementInProgress)

	// A rejection releases the place even after the application's submission window closes.
	posting = post()
	first, second = apply(posting.ID, adult, 201), apply(posting.ID, minor, 201)
	selected = selectApplicant(first.ID, 200)
	change("job-seekers/contracts", "decision", selected.ContractID, `{"decision":"reject"}`, adult, 200)
	if err := tx.Model(&posting).Update("details", gorm.Expr("jsonb_set(details, '{apply_deadline}', to_jsonb(?::text))", now.AddDate(0, 0, -2).Format(time.DateOnly))).Error; err != nil {
		t.Fatal(err)
	}
	apply(posting.ID, other, 409)
	selected = selectApplicant(second.ID, 200)
	change("job-seekers/contracts", "decision", selected.ContractID, `{"decision":"approve"}`, minor, 200)
	change("parents/contract-approvals", "decision", selected.ContractID, `{"decision":"approve"}`, parent, 200)
	contract(selected.ContractID, parent, entities.AwaitingEmployerPayment)
	payment = pay("wrong-amount", 200)
	gateway.result = ports.VerifiedWorkPayment{Status: "paid", AmountToman: details.BudgetToman - 1, PaidAt: time.Now().Add(-time.Second), Reference: "mismatch-" + payment.ID}
	callback = fmt.Sprintf(`{"payment_id":%q}`, payment.ID)
	call("POST", "/v1/payments/callback/gateway", callback, "", 200, nil)
	unfunded := contract(selected.ContractID, employer, entities.AwaitingEmployerPayment)
	if unfunded.PaymentStatus != entities.PaymentReconciliation || unfunded.HeldAmountToman != 0 {
		t.Fatalf("mismatched payment: %+v", unfunded)
	}
	pay("blocked-after-mismatch", 409)
	if err := tx.Model(&models.WorkAgreementRow{}).Where("id = ?", selected.ContractID).
		Update("starts_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	contract(selected.ContractID, employer, entities.AgreementExpired)

	posting = post()
	first, waiting = apply(posting.ID, adult, 201), apply(posting.ID, other, 201)
	selected = selectApplicant(first.ID, 200)
	change("job-seekers/contracts", "decision", selected.ContractID, `{"decision":"approve"}`, adult, 200)
	gateway.offline = true
	pay("reserved-while-offline", 503)
	checkoutCalls := gateway.created
	gateway.simulate = true
	simulated := pay("local-test", 200)
	if simulated.Status != entities.PaymentSimulated || simulated.PaymentURL != "" || simulated.PaidAt != nil ||
		pay("another-local-key", 200).ID != simulated.ID || gateway.created != checkoutCalls {
		t.Fatalf("unexpected simulated payment: %+v", simulated)
	}
	scheduled := contract(selected.ContractID, employer, entities.AgreementScheduled)
	if scheduled.PaymentStatus != entities.PaymentSimulated || scheduled.HeldAmountToman != 0 || scheduled.FundedAt != nil {
		t.Fatalf("simulation recorded real funds: %+v", scheduled)
	}
	closed = entities.JobApplication{}
	if err := tx.Table("job_applications").Take(&closed, waiting.ID).Error; err != nil || closed.Status != entities.JobApplicationClosed {
		t.Fatalf("pending application was not closed after simulation: %+v (%v)", closed, err)
	}
	gateway.simulate = false
	pay("reserved-while-offline", 409)

	const collaborations = "/v1/job-seekers/collaborations"
	call("GET", collaborations, "", employer, http.StatusUnauthorized, nil)
	call("GET", collaborations+"?tab=unknown", "", adult, http.StatusBadRequest, nil)
	var page entities.JobSeekerCollaborationPage
	call("GET", collaborations+"?tab=active&limit=1", "", adult, http.StatusOK, &page)
	if page.Total != 1 || page.ActiveCount != 1 || len(page.Data) != 1 {
		t.Fatalf("active collaborations: %+v", page)
	}
	card := page.Data[0]
	if card.ContractID != selected.ContractID || card.Status != entities.AgreementScheduled ||
		card.Title != posting.Title || card.EmployerName != "Individual Employer" || card.DeliveryDeadline != details.DeliveryDeadline ||
		card.OpportunityType != entities.WorkPosting || card.Progress.CompletedSteps != 3 || card.Progress.TotalSteps != 5 {
		t.Fatalf("collaboration card: %+v", card)
	}
	call("GET", collaborations+"?tab=cancelled&limit=1&offset=2", "", adult, http.StatusOK, &page)
	if page.Total != 2 || page.ActiveCount != 1 || page.Data == nil || len(page.Data) != 0 {
		t.Fatalf("cancelled collaborations: %+v", page)
	}
	// The dashboard reads completed agreements once the completion flow records them.
	if err := tx.Model(&models.WorkAgreementRow{}).Where("id = ?", selected.ContractID).Update("status", entities.AgreementCompleted).Error; err != nil {
		t.Fatal(err)
	}
	call("GET", collaborations+"?tab=completed", "", adult, http.StatusOK, &page)
	if page.Total != 1 || page.ActiveCount != 0 || len(page.Data) != 1 || page.Data[0].Progress.CompletedSteps != 5 {
		t.Fatalf("completed collaborations: %+v", page)
	}

	checkFundedAgreementWorkflow(t, router, call, gateway, funded.ID, funded.AmountToman, employer, other, admin)
	checkInternshipAgreementWorkflow(t, tx, router, call, gateway, employerID, employer, adult, admin)
	posting = post()
	first, second = apply(posting.ID, adult, 201), apply(posting.ID, other, 201)
	selected = selectApplicant(first.ID, 200)
	change("job-seekers/contracts", "decision", selected.ContractID, `{"decision":"approve"}`, adult, 200)
	if err := tx.Model(&models.WorkAgreementRow{}).Where("id = ?", selected.ContractID).
		Update("payment_deadline", now.Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	pay("after-deadline", 409)
	change("job-seekers/contracts", "cancellation", selected.ContractID, "", adult, 200)
	contract(selected.ContractID, adult, entities.AgreementSeekerCancelled)
	selectApplicant(second.ID, 200)

	location, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().In(location).Format(time.DateOnly)
	posting = post()
	sameDayPosting := fmt.Sprintf(`{"title":"Same-day project","description":"Deliver today","details":{
		"category":"design","work_mode":"online","apply_deadline":%q,"start_date":%q,"delivery_deadline":%q,
		"minimum_age":15,"maximum_age":22,"accept_under_18":true,"requires_parent_approval":true,"budget_toman":%d}}`,
		today, today, today, details.BudgetToman)
	call("PUT", fmt.Sprintf("/v1/employer/job-postings/%d", posting.ID), sameDayPosting, employer, 204, nil)
	call("GET", fmt.Sprintf("/v1/opportunities/%d", posting.ID), "", "", 200, &public)
	if public.Details.DeliveryDeadline != today || public.DurationDays != 1 {
		t.Fatalf("same-day posting details: %+v", public)
	}
	sameDay := apply(posting.ID, minor, 201)
	selected = selectApplicant(sameDay.ID, 200)
	sameDayAgreement := contract(selected.ContractID, minor, entities.AwaitingSeekerApproval)
	startOfDay := sameDayAgreement.StartsAt.In(location)
	if startOfDay.Format(time.DateOnly) != today || sameDayAgreement.SeekerDecisionDeadline == nil ||
		!sameDayAgreement.SeekerDecisionDeadline.Equal(startOfDay.AddDate(0, 0, 1)) {
		t.Fatalf("same-day agreement dates: %+v", sameDayAgreement)
	}
	var tracked entities.JobSeekerJobApplication
	call("GET", fmt.Sprintf("/v1/job-seekers/applications/%d", sameDay.ID), "", minor, 200, &tracked)
	if tracked.ContractStatus != entities.AwaitingSeekerApproval {
		t.Fatalf("same-day application contract status: %s", tracked.ContractStatus)
	}
	change("job-seekers/contracts", "decision", selected.ContractID, `{"decision":"approve"}`, minor, 200)
	contract(selected.ContractID, parent, entities.AwaitingParentApproval)
	change("parents/contract-approvals", "decision", selected.ContractID, `{"decision":"approve"}`, parent, 200)
	contract(selected.ContractID, employer, entities.AwaitingEmployerPayment)
	gateway.offline = false
	payment = pay("same-day-payment", 200)
	gateway.result = ports.VerifiedWorkPayment{Status: "paid", AmountToman: details.BudgetToman, PaidAt: time.Now(), Reference: "same-day-" + payment.ID}
	call("POST", "/v1/payments/callback/gateway", fmt.Sprintf(`{"payment_id":%q}`, payment.ID), "", 200, nil)
	inProgress := contract(selected.ContractID, employer, entities.AgreementInProgress)
	if inProgress.DeliveryDeadline != today || inProgress.DeliveryOverdue {
		t.Fatalf("same-day delivery deadline: %+v", inProgress)
	}
	var delivery entities.AgreementDelivery
	call("POST", fmt.Sprintf("/v1/job-seekers/contracts/%d/deliveries", selected.ContractID),
		`{"description":"Work delivered today"}`, minor, 201, &delivery)
	call("PUT", fmt.Sprintf("/v1/employer/contracts/%d/deliveries/%d/decision", selected.ContractID, delivery.ID),
		`{"decision":"approve"}`, employer, 200, nil)
	call("POST", fmt.Sprintf("/v1/admin/contracts/%d/settlement", selected.ContractID),
		fmt.Sprintf(`{"status":"completed","reference":"same-day-payout-%d","seeker_amount_toman":%d}`, selected.ContractID, details.BudgetToman),
		admin, 200, nil)
	contract(selected.ContractID, minor, entities.AgreementCompleted)
}
