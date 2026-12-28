package persistence_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
	"zedlancer/backend/internal/infrastructure/persistence/models"
	"zedlancer/backend/internal/infrastructure/persistence/repositories/postgres"
	"zedlancer/backend/internal/infrastructure/security"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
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
	var priorReviewStatus string
	if err := tx.Table("individual_employers").Select("review_status").Where("employer_id = ?", employerID).Row().Scan(&priorReviewStatus); err != nil {
		t.Fatal(err)
	}
	if err := tx.Table("individual_employers").Where("employer_id = ?", employerID).Update("review_status", "approved").Error; err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Table("individual_employers").Where("employer_id = ?", employerID).Update("review_status", priorReviewStatus).Error; err != nil {
			t.Error(err)
		}
	}()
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
	today := now.In(entities.AgreementTimeZone()).Format(time.DateOnly)
	end := details.DeliveryDeadline
	const total int64 = 10001
	terms := fmt.Sprintf(`{"amount_toman":%d,"start_date":%q,"delivery_deadline":%q}`, total, today, end)
	versions := fmt.Sprintf(`[
		{"title":"Draft","description":"Draft layouts","delivery_date":%q,"payment_percent":33},
		{"title":"Design","description":"Design files and review","delivery_date":%q,"payment_percent":33},
		{"title":"Final","description":"Final files and documentation","delivery_date":%q,"payment_percent":34}]`, end, end, end)
	plan := func(base int, versions string) string {
		return fmt.Sprintf(`{"base_revision":%d,"versions":%s}`, base, versions)
	}
	sign := func(revision int) string {
		return fmt.Sprintf(`{"revision":%d,"accepted":true}`, revision)
	}

	apply(posting.ID, seeker(23, nil), http.StatusForbidden)
	first, second := apply(posting.ID, minor, http.StatusCreated), apply(posting.ID, adult, http.StatusCreated)
	selected := selectApplicant(first.ID, http.StatusOK)
	var ticketChoices entities.TicketOptionsPage
	call("GET", "/v1/tickets/options/collaboration", "", minor, http.StatusOK, &ticketChoices)
	if !slices.ContainsFunc(ticketChoices.Options, func(option entities.TicketReferenceOption) bool {
		return option.Kind == entities.TicketAgreement && option.ID == selected.ContractID
	}) {
		t.Fatalf("agreement under negotiation is missing from ticket options: %+v", ticketChoices)
	}
	if selected.ContractID == 0 || selected.ContractStatus != entities.AwaitingWorkTerms {
		t.Fatalf("selection: %+v", selected)
	}
	selectApplicant(second.ID, http.StatusConflict)
	workPath := func(auth string) string {
		group := "job-seekers"
		switch auth {
		case employer:
			group = "employer"
		case parent:
			group = "parents"
		case admin:
			group = "admin"
		}
		return fmt.Sprintf("/v1/%s/work-agreements/%d", group, selected.ContractID)
	}
	collaborationPath := func(auth string) string {
		return strings.Replace(workPath(auth), "/work-agreements/", "/work-collaborations/", 1)
	}

	contractPath := fmt.Sprintf("/v1/contracts/%d", selected.ContractID)
	put := func(path, body, auth string, status int) {
		t.Helper()
		call(http.MethodPut, workPath(auth)+path, body, auth, status, nil)
	}
	call(http.MethodGet, contractPath, "", other, http.StatusNotFound, nil)
	var draft map[string]json.RawMessage
	call(http.MethodGet, workPath(employer), "", employer, http.StatusOK, &draft)
	var actions []shared.WorkActionResponse
	if err := json.Unmarshal(draft["actions"], &actions); err != nil || len(draft) != 5 ||
		len(actions) != 2 || actions[0].Method != http.MethodPut || actions[0].Path != workPath(employer)+"/terms" {
		t.Fatalf("unexpected employer draft response: %+v, actions %+v (%v)", draft, actions, err)
	}
	var seekerDraft shared.WorkAgreementResponse
	call(http.MethodGet, workPath(minor), "", minor, http.StatusOK, &seekerDraft)
	if seekerDraft.Chat == nil || seekerDraft.Chat.WebSocketPath != workPath(minor)+"/chat/ws" {
		t.Fatalf("chat unavailable at applicant selection: %+v", seekerDraft.Chat)
	}
	if seekerDraft.Actions == nil || len(seekerDraft.Actions) != 0 {
		t.Fatalf("job seeker should have no action before terms are submitted: %+v", seekerDraft.Actions)
	}
	call(http.MethodGet, workPath(employer), "", minor, http.StatusUnauthorized, nil)
	call(http.MethodGet, workPath(minor), "", employer, http.StatusUnauthorized, nil)
	call(http.MethodGet, workPath(other), "", other, http.StatusNotFound, nil)
	call(http.MethodGet, collaborationPath(employer), "", employer, http.StatusNotFound, nil)
	call(http.MethodGet, collaborationPath(minor)+"/ratings", "", minor, http.StatusNotFound, nil)
	call(http.MethodPut, fmt.Sprintf("/v1/work-agreements/%d/terms", selected.ContractID), terms, employer, http.StatusNotFound, nil)
	call(http.MethodPut, workPath(employer)+"/terms", terms, minor, http.StatusUnauthorized, nil)
	var workList []shared.WorkAgreementSummaryResponse
	call(http.MethodGet, "/v1/job-seekers/work-agreements?status=awaiting_work_terms", "", minor, http.StatusOK, &workList)
	if len(workList) != 1 || workList[0].ID != selected.ContractID {
		t.Fatalf("work list did not include the selected applicant's agreement: %+v", workList)
	}
	checkClosedChat := checkWorkChatAfterSelection(t, router, call, workPath, employer, minor, other, parent)
	put("/delivery-plan", plan(0, versions), employer, http.StatusConflict)
	put("/terms", terms, employer, http.StatusOK)
	agreement := contract(selected.ContractID, minor, entities.AwaitingWorkTermsApproval)
	if agreement.Work == nil || !agreement.RequiresParentApproval || agreement.Work.Terms.AmountToman != total ||
		agreement.Work.Terms.ReleaseMode != entities.WorkReleasePerVersion {
		t.Fatalf("work terms did not include the parent requirement and agreed amount: %+v", agreement)
	}
	put("/terms", terms, employer, http.StatusConflict)
	call(http.MethodPut, fmt.Sprintf("/v1/job-seekers/contracts/%d/decision", selected.ContractID), `{"decision":"approve"}`, minor, http.StatusNotFound, nil)
	call(http.MethodGet, contractPath+"/versions", "", employer, http.StatusNotFound, nil)
	put("/terms/approval", "", minor, http.StatusOK)
	contract(selected.ContractID, minor, entities.AwaitingWorkPlan)
	put("/delivery-plan", plan(0, "[]"), employer, http.StatusBadRequest)
	put("/delivery-plan", plan(0, strings.Replace(versions, "34", "35", 1)), employer, http.StatusBadRequest)
	put("/delivery-plan", plan(0, versions), employer, http.StatusOK)
	put("/delivery-plan/review", `{"revision":1,"decision":"request_changes","comments":[{"version":4,"comment":"Unknown version"}]}`, minor, http.StatusBadRequest)
	put("/delivery-plan/review", `{"revision":1,"decision":"request_changes","comments":[{"version":2,"comment":"Include source files"}]}`, minor, http.StatusOK)
	review := contract(selected.ContractID, employer, entities.AwaitingWorkPlan)
	if comments := review.Work.DeliveryPlans[0].Comments; len(comments) != 1 || comments[0].Version != 2 {
		t.Fatalf("missing whole-version comment: %+v", comments)
	}
	put("/delivery-plan", plan(0, versions), employer, http.StatusConflict)
	put("/delivery-plan", plan(1, strings.Replace(versions, "Design files and review", "Design source files and review", 1)), employer, http.StatusOK)
	put("/delivery-plan/review", `{"revision":1,"decision":"approve"}`, minor, http.StatusConflict)
	put("/delivery-plan/review", `{"revision":2,"decision":"approve"}`, minor, http.StatusOK)
	put("/final-approval", sign(1), employer, http.StatusConflict)
	put("/final-approval", sign(2), employer, http.StatusOK)
	oneSignature := contract(selected.ContractID, minor, entities.AwaitingWorkFinalApproval)
	if oneSignature.Work.EmployerApprovedAt == nil || oneSignature.Work.JobSeekerApprovedAt != nil || oneSignature.FundedAt != nil {
		t.Fatalf("final signature state: %+v", oneSignature.Work)
	}
	put("/final-approval", sign(2), minor, http.StatusOK)
	contract(selected.ContractID, parent, entities.AwaitingParentApproval)
	call(http.MethodGet, collaborationPath(employer), "", employer, http.StatusNotFound, nil)
	var pending []entities.WorkAgreement
	call(http.MethodGet, "/v1/parents/contract-approvals?status=pending", "", parent, http.StatusOK, &pending)
	if len(pending) != 1 || pending[0].ID != selected.ContractID {
		t.Fatalf("parent queue: %+v", pending)
	}
	if err := tx.Exec(`INSERT INTO employer_wallets (employer_id, balance_toman) VALUES (?, 0)
		ON CONFLICT (employer_id) DO UPDATE SET balance_toman = 0`, employerID).Error; err != nil {
		t.Fatal(err)
	}
	put("/parent-decision", `{"revision":2,"decision":"approve"}`, parent, http.StatusOK)
	var agreed shared.WorkAgreementResponse
	call(http.MethodGet, workPath(employer), "", employer, http.StatusOK, &agreed)
	if agreed.CollaborationPath != collaborationPath(employer) || len(agreed.Actions) != 0 {
		t.Fatalf("approved agreement did not link to the collaboration: %+v", agreed)
	}
	var funding shared.WorkCollaborationResponse
	call(http.MethodGet, agreed.CollaborationPath, "", employer, http.StatusOK, &funding)
	if funding.Funding == nil || funding.Funding.ShortfallToman != total || len(funding.Actions) != 1 ||
		funding.Actions[0].Path != fmt.Sprintf("/v1/employer/finance/contracts/%d/fund", selected.ContractID) {
		t.Fatalf("incorrect collaboration funding response: %+v", funding)
	}
	call(http.MethodGet, "/v1/job-seekers/work-collaborations", "", minor, http.StatusOK, &workList)
	if len(workList) != 1 || workList[0].ID != selected.ContractID {
		t.Fatalf("approved contract missing from collaborations: %+v", workList)
	}
	call(http.MethodGet, "/v1/job-seekers/work-agreements", "", minor, http.StatusOK, &workList)
	if len(workList) != 0 {
		t.Fatalf("collaboration listed among negotiations: %+v", workList)
	}
	put("/final-approval", sign(2), employer, http.StatusConflict)

	unfunded := contract(selected.ContractID, employer, entities.AwaitingWorkFunding)
	if unfunded.Work.FundingShortfallToman == nil || *unfunded.Work.FundingShortfallToman != total || unfunded.HeldAmountToman != 0 {
		t.Fatalf("incorrect funding shortfall: %+v", unfunded)
	}
	req, resp := newAgreementPaymentRequest(fmt.Sprintf("/v1/employer/contracts/%d/payments", selected.ContractID), employer, "old-payment")
	router.ServeHTTP(resp, req)
	if resp.Code != http.StatusNotFound {
		t.Fatalf("legacy work checkout is available: %d %s", resp.Code, resp.Body)
	}
	fundPath := funding.Actions[0].Path
	var reserved entities.FinanceFunding
	call(http.MethodPost, fundPath, "", employer, http.StatusOK, &reserved)
	if reserved.Status != "unfunded" || reserved.ShortfallToman != total {
		t.Fatalf("unexpected funding response: %+v", reserved)
	}
	call(http.MethodPost, collaborationPath(employer)+"/wallet/top-up", "", employer, http.StatusNotFound, nil)
	checkFinanceTopUps(t, router, gateway, employer, minor, admin, fundPath, selected.ContractID, total)
	funded := contract(selected.ContractID, employer, entities.AgreementInProgress)
	if funded.HeldAmountToman != total || funded.PaymentStatus != entities.PaymentHeld || funded.Work.CurrentVersion != 1 ||
		funded.Work.WalletBalanceToman == nil || *funded.Work.WalletBalanceToman != 0 {
		t.Fatalf("work must debit the wallet once and bypass checkout: %+v", funded)
	}
	var closed entities.JobApplication
	if err := tx.Table("job_applications").Take(&closed, second.ID).Error; err != nil ||
		closed.Status != entities.JobApplicationClosed || closed.ClosedReason != "posting_filled" {
		t.Fatalf("remaining application was not closed: %+v (%v)", closed, err)
	}

	attemptPath := func(version, attempt int) string {
		return fmt.Sprintf("/versions/%d/submissions/%d", version, attempt)
	}
	upload := func(auth string, version, attempt int, status int) {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		file, err := writer.CreateFormFile("attachments", "result.pdf")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte("%PDF-1.7\nWork evidence")); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPut, collaborationPath(auth)+attemptPath(version, attempt), &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("Authorization", auth)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		if resp.Code != status || strings.Contains(resp.Body.String(), "contracts/") {
			t.Fatalf("upload %d/%d: %d %s", version, attempt, resp.Code, resp.Body)
		}
	}
	const approve = `{"decision":"approve"}`
	reviewVersion := func(path, body, auth string, status int) {
		t.Helper()
		call(http.MethodPut, collaborationPath(auth)+path, body, auth, status, nil)
	}
	call(http.MethodPut, workPath(employer)+attemptPath(1, 1)+"/review", approve, employer, http.StatusNotFound, nil)
	call(http.MethodGet, workPath(minor)+"/ratings", "", minor, http.StatusNotFound, nil)
	call(http.MethodPost, collaborationPath(minor)+"/ratings", `{"score":5}`, minor, http.StatusConflict, nil)
	upload(minor, 2, 1, http.StatusConflict)
	upload(minor, 1, 1, http.StatusCreated)
	upload(minor, 1, 1, http.StatusConflict)
	var submitted shared.WorkCollaborationResponse
	call(http.MethodGet, collaborationPath(employer), "", employer, http.StatusOK, &submitted)
	if len(submitted.Actions) != 1 || submitted.Actions[0].Path != collaborationPath(employer)+attemptPath(1, 1)+"/review" {
		t.Fatalf("missing submission review action: %+v", submitted.Actions)
	}
	attachments := submitted.Deliveries[0].Submission.Attachments
	if len(attachments) != 1 || attachments[0].ID != 1 || attachments[0].Name != "result.pdf" ||
		attachments[0].DownloadPath != collaborationPath(employer)+attemptPath(1, 1)+"/attachments/1" {
		t.Fatalf("missing downloadable attachment: %+v", attachments)
	}
	evidence := attachments[0].DownloadPath
	call(http.MethodGet, evidence, "", employer, http.StatusOK, nil)
	call(http.MethodGet, collaborationPath(other)+attemptPath(1, 1)+"/attachments/1", "", other, http.StatusNotFound, nil)
	call(http.MethodGet, evidence, "", parent, http.StatusUnauthorized, nil)
	reviewVersion(attemptPath(1, 1)+"/review", `{"decision":"request_correction"}`, employer, http.StatusBadRequest)
	reviewVersion(attemptPath(1, 1)+"/review", `{"decision":"request_correction","comment":"Fix cropping"}`, employer, http.StatusOK)
	correction := contract(selected.ContractID, minor, entities.AgreementInProgress)
	if correction.Work.NextAttempt != 2 || correction.Work.ReleasedToman != 0 || correction.HeldAmountToman != total {
		t.Fatalf("corrections must leave the full amount held: %+v", correction)
	}
	upload(minor, 1, 2, http.StatusCreated)
	reviewVersion(attemptPath(1, 1)+"/review", approve, employer, http.StatusConflict)
	reviewVersion(attemptPath(1, 2)+"/review", approve, employer, http.StatusOK)
	firstPaid := contract(selected.ContractID, minor, entities.AgreementInProgress)
	if firstPaid.Work.CurrentVersion != 2 || firstPaid.Work.ReleasedToman != 3300 ||
		firstPaid.Work.WalletBalanceToman == nil || *firstPaid.Work.WalletBalanceToman != 3300 || firstPaid.HeldAmountToman != total-3300 {
		t.Fatalf("first version payment: %+v", firstPaid)
	}
	reviewVersion(attemptPath(1, 2)+"/review", approve, employer, http.StatusConflict)
	upload(minor, 2, 1, http.StatusCreated)
	reviewVersion(attemptPath(2, 1)+"/review", approve, employer, http.StatusOK)
	upload(minor, 3, 1, http.StatusCreated)
	checkClosedChat(func() {
		reviewVersion(attemptPath(3, 1)+"/review", approve, employer, http.StatusOK)
	})
	completed := contract(selected.ContractID, minor, entities.AgreementCompleted)
	if completed.HeldAmountToman != 0 || completed.PaymentStatus != entities.PaymentReleased || completed.Work.ReleasedToman != total ||
		completed.Work.Deliveries[2].ReleasedToman != 3401 || *completed.Work.WalletBalanceToman != total || completed.Work.CompletedAt == nil {
		t.Fatalf("final settlement: %+v", completed)
	}
	reviewVersion(attemptPath(3, 1)+"/review", approve, employer, http.StatusConflict)
	checkFinanceWithdrawals(t, tx, router, minor, other, admin, first.JobSeekerID, total)
	call(http.MethodPost, collaborationPath(minor)+"/ratings", `{"score":6}`, minor, http.StatusBadRequest, nil)
	call(http.MethodPost, collaborationPath(minor)+"/ratings", `{"score":5,"comment":"Great collaboration"}`, minor, http.StatusOK, nil)
	call(http.MethodPost, collaborationPath(employer)+"/ratings", `{"score":4,"comment":"Good delivery"}`, employer, http.StatusOK, nil)
	call(http.MethodPost, collaborationPath(minor)+"/ratings", `{"score":3}`, minor, http.StatusConflict, nil)
	var ratings []entities.AgreementRating
	call(http.MethodGet, collaborationPath(admin)+"/ratings", "", admin, http.StatusOK, &ratings)
	if len(ratings) != 2 || ratings[1].Comment != "Good delivery" {
		t.Fatalf("admin ratings: %+v", ratings)
	}

	var page entities.JobSeekerCollaborationPage
	call(http.MethodGet, "/v1/job-seekers/collaborations?tab=completed", "", minor, http.StatusOK, &page)
	if len(page.Data) != 1 || page.Data[0].Progress.CompletedSteps != 6 || page.Data[0].OpportunityType != entities.WorkPosting {
		t.Fatalf("completed collaboration card: %+v", page)
	}
	passport := postgres.NewSkillPassportRepository(tx)
	project, err := passport.Project(context.Background(), first.JobSeekerID, selected.ContractID)
	if err != nil || len(project.Attachments) != 1 {
		t.Fatalf("final evidence unavailable in the skill passport: %+v (%v)", project, err)
	}
	history, err := passport.Collaborations(context.Background(), first.JobSeekerID, 10, 0)
	if err != nil || len(history.Items) != 1 || history.Items[0].RevisionCount != 1 {
		t.Fatalf("work history unavailable in the skill passport: %+v (%v)", history, err)
	}
	reviews, err := passport.EmployerReviews(context.Background(), first.JobSeekerID, 10, 0)
	if err != nil || len(reviews.Items) != 1 || reviews.Items[0].Score != 4 {
		t.Fatalf("employer review unavailable in the skill passport: %+v (%v)", reviews, err)
	}

	// An existing wallet balance funds an end-paid agreement without a new checkout.
	posting = post()
	single := apply(posting.ID, adult, http.StatusCreated)
	selected = selectApplicant(single.ID, http.StatusOK)
	put("/terms", fmt.Sprintf(`{"amount_toman":%d,"start_date":%q,"delivery_deadline":%q,"release_mode":"end"}`, total, startDate, end), employer, http.StatusOK)
	put("/terms/approval", "", adult, http.StatusOK)
	put("/delivery-plan", plan(0, fmt.Sprintf(`[{"title":"Draft","description":"Draft files","delivery_date":%q,"payment_percent":33},{"title":"Final","description":"Final files","delivery_date":%q,"payment_percent":67}]`, startDate, end)), employer, http.StatusOK)
	put("/delivery-plan/review", `{"revision":1,"decision":"approve"}`, adult, http.StatusOK)
	put("/final-approval", sign(1), adult, http.StatusOK)
	if err := tx.Model(&models.EmployerWalletModel{}).Where("employer_id = ?", employerID).Update("balance_toman", total).Error; err != nil {
		t.Fatal(err)
	}
	var handoff shared.WorkAgreementResponse
	call(http.MethodPut, workPath(employer)+"/final-approval", sign(1), employer, http.StatusOK, &handoff)
	if handoff.CollaborationPath != collaborationPath(employer) || handoff.Status != entities.AgreementScheduled || len(handoff.Actions) != 0 {
		t.Fatalf("final approval did not hand off to scheduled collaboration: %+v", handoff)
	}
	contract(selected.ContractID, adult, entities.AgreementScheduled)
	if err := tx.Model(&models.WorkAgreementRow{}).Where("id = ?", selected.ContractID).Update("starts_at", now.Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	upload(adult, 1, 1, http.StatusCreated)
	reviewVersion(attemptPath(1, 1)+"/review", approve, employer, http.StatusOK)
	const finance = "/v1/job-seekers/finance"
	statementPath := fmt.Sprintf("%s/contracts/%d", finance, selected.ContractID)
	var statement entities.FinanceContractStatement
	call(http.MethodGet, statementPath, "", adult, http.StatusOK, &statement)
	call(http.MethodGet, statementPath, "", other, http.StatusNotFound, nil)
	if statement.PaymentMode != "end" || statement.ApprovedAmountToman != 3300 || statement.ReleasedToman != 0 || statement.HeldToman != total {
		t.Fatalf("end-paid approval released funds early: %+v", statement)
	}
	const partialSavepoint = "finance_end_partial"
	if err := tx.SavePoint(partialSavepoint).Error; err != nil {
		t.Fatal(err)
	}
	partialPath := fmt.Sprintf("/v1/admin/finance/contracts/%d/partial-settlement", selected.ContractID)
	const partialBody = `{"reason":"Final delivery deadline missed"}`
	call(http.MethodPost, partialPath, partialBody, admin, http.StatusConflict, nil)
	if err := tx.Model(&models.WorkAgreementRow{}).Where("id = ?", selected.ContractID).Update("ends_at", now.AddDate(0, 0, -2)).Error; err != nil {
		t.Fatal(err)
	}
	call(http.MethodPost, partialPath, partialBody, admin, http.StatusOK, &statement)
	call(http.MethodPost, partialPath, partialBody, admin, http.StatusOK, &statement)
	if statement.HeldToman != 0 || statement.FundedToman != total || statement.ReleasedToman != 3300 ||
		statement.RefundedToman != total-3300 || statement.SettlementStatus != "settled" {
		t.Fatalf("partial settlement not conserved: %+v", statement)
	}
	if err := tx.RollbackTo(partialSavepoint).Error; err != nil {
		t.Fatal(err)
	}
	upload(adult, 2, 1, http.StatusCreated)
	reviewVersion(attemptPath(2, 1)+"/review", approve, employer, http.StatusOK)
	call(http.MethodGet, statementPath, "", adult, http.StatusOK, &statement)
	if statement.ApprovedAmountToman != total || statement.ReleasedToman != total || statement.HeldToman != 0 {
		t.Fatalf("end-paid release did not match the funded total: %+v", statement)
	}
	checkInternshipAgreementWorkflow(t, tx, router, call, gateway, employerID, employer, adult, admin)
	checkTicketFlow(t, router, call, posting.ID, completed.ID, minor, adult, employer, parent, admin)
	checkPostingBasedWorkPlan(t, tx, call, employerID, employer, adult)
}
