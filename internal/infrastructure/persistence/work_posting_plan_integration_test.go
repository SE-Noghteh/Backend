package persistence_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
)

func checkPostingBasedWorkPlan(t *testing.T, tx *gorm.DB, call agreementTestCall, employerID uint64, employer, seeker string) {
	t.Helper()
	const savepoint = "posting_based_work_plan"
	if err := tx.SavePoint(savepoint).Error; err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.RollbackTo(savepoint).Error; err != nil {
			t.Fatal(err)
		}
	}()
	if err := tx.Table("individual_employers").Where("employer_id = ?", employerID).Update("review_status", "approved").Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(entities.AgreementTimeZone())
	start := now.AddDate(0, 0, 3).Format(time.DateOnly)
	end := now.AddDate(0, 0, 7).Format(time.DateOnly)
	var catalog struct {
		Skills []string `json:"skills"`
	}
	call("GET", "/v1/skills", "", "", http.StatusOK, &catalog)
	const selectedSkill = "طراحی رابط کاربری"
	if !slices.Contains(catalog.Skills, selectedSkill) {
		t.Fatalf("skill catalog is missing %q", selectedSkill)
	}
	details := map[string]any{
		"category": "Design", "skills": []string{selectedSkill}, "expected_output": "A complete design",
		"delivery_format": "Figma", "apply_deadline": start, "start_date": start, "delivery_deadline": end, "budget_toman": 150_000,
	}
	versions := []entities.WorkVersionInput{
		{Title: "Draft", Description: "Initial wireframe", AcceptanceCriteria: "Includes the home page", DeliveryDate: start, PaymentPercent: 40},
		{Title: "Final", Description: "Design with source files", AcceptanceCriteria: "Editable design", DeliveryDate: end, PaymentPercent: 60},
	}
	encode := func() string {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"title": "Design project", "description": "Create a design", "details": details})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	const postings = "/v1/employer/job-postings"
	details["start_date"], details["minimum_age"], details["maximum_age"] = "2027-02-29", 22, 14
	var invalid struct {
		Messages map[string]string `json:"messages"`
	}
	call("POST", postings+"/drafts", encode(), employer, http.StatusBadRequest, &invalid)
	if len(invalid.Messages) != 2 || !strings.Contains(invalid.Messages["details.start_date"], "YYYY-MM-DD") ||
		!strings.Contains(invalid.Messages["details.maximum_age"], "حداقل سن") {
		t.Fatalf("draft should explain both invalid fields: %+v", invalid.Messages)
	}
	details["start_date"] = start
	delete(details, "minimum_age")
	delete(details, "maximum_age")

	details["skills"] = []string{"Figma"}
	invalid.Messages = nil
	call("POST", postings+"/drafts", encode(), employer, http.StatusBadRequest, &invalid)
	if !strings.Contains(invalid.Messages["details.skills[0]"], "/v1/skills") {
		t.Fatalf("draft should identify the skill outside the catalog: %+v", invalid.Messages)
	}
	details["skills"] = []string{selectedSkill}

	details["versions"] = versions
	versions[1].PaymentPercent = 50
	call("POST", postings+"/drafts", encode(), employer, http.StatusBadRequest, nil)
	versions[1].PaymentPercent = 60
	var draft entities.JobPosting
	call("POST", postings+"/drafts", encode(), employer, http.StatusCreated, &draft)
	if draft.ID == 0 || draft.Status != "draft" {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	postingPath := fmt.Sprintf("%s/%d", postings, draft.ID)
	details["skills"] = []string{selectedSkill, "Figma"}
	invalid.Messages = nil
	call("PUT", postingPath, encode(), employer, http.StatusBadRequest, &invalid)
	if !strings.Contains(invalid.Messages["details.skills[1]"], "/v1/skills") {
		t.Fatalf("edit should identify the skill outside the catalog: %+v", invalid.Messages)
	}
	details["skills"] = []string{selectedSkill}
	var preview struct {
		Status  string                     `json:"status"`
		Details entities.JobPostingDetails `json:"details"`
	}
	call("GET", postingPath, "", employer, http.StatusOK, &preview)
	if preview.Status != "draft" || preview.Details.ExpectedOutput != "A complete design" ||
		!slices.Equal(preview.Details.Skills, []string{selectedSkill}) || len(preview.Details.Versions) != 2 ||
		preview.Details.Versions[1].AcceptanceCriteria != "Editable design" || preview.Details.MinimumAge != 14 || preview.Details.MaximumAge != 100 {
		t.Fatalf("preview missing posting data: %+v", preview)
	}
	call("GET", fmt.Sprintf("/v1/opportunities/%d", draft.ID), "", "", http.StatusNotFound, nil)
	call("POST", postingPath+"/publish", "", employer, http.StatusPaymentRequired, nil)
	seedFinanceEmployerBalance(t, tx, employerID, entities.JobPostingPublicationFeeToman)
	var receipt, retry entities.JobPostingPublication
	call("POST", postingPath+"/publish", "", employer, http.StatusOK, &receipt)
	call("POST", postingPath+"/publish", "", employer, http.StatusOK, &retry)
	if receipt.ID != draft.ID || retry != receipt || receipt.BalanceAfterToman != 0 {
		t.Fatalf("draft publication is not idempotent: %+v %+v", receipt, retry)
	}

	selectDraft := func(postingID uint64) entities.JobApplication {
		t.Helper()
		var app entities.JobApplication
		call("POST", fmt.Sprintf("/v1/job-seekers/opportunities/%d/applications", postingID), "", seeker, http.StatusCreated, &app)
		call("PUT", fmt.Sprintf("/v1/employer/applications/%d/decision", app.ID), `{"decision":"approve"}`, employer, http.StatusOK, &app)
		if app.ContractID == 0 || app.ContractStatus != entities.AwaitingWorkPlanReview {
			t.Fatalf("posting plan was not copied into the agreement: %+v", app)
		}
		return app
	}
	app := selectDraft(draft.ID)
	seekerPath := fmt.Sprintf("/v1/job-seekers/work-agreements/%d", app.ContractID)
	employerPath := fmt.Sprintf("/v1/employer/work-agreements/%d", app.ContractID)
	var agreement shared.WorkAgreementResponse
	call("GET", employerPath, "", employer, http.StatusOK, &agreement)
	if agreement.DeliveryPlan.Revision != 1 || agreement.Terms.AmountToman != 150_000 || agreement.ExpectedOutput != "A complete design" ||
		agreement.DeliveryPlan.Versions[1].AcceptanceCriteria != "Editable design" {
		t.Fatalf("incorrect posting snapshot: %+v", agreement)
	}

	review := seekerPath + "/delivery-plan/review"
	call("PUT", review, `{"revision":1,"decision":"approve","version":1}`, seeker, http.StatusOK, &agreement)
	if agreement.Status != entities.AwaitingWorkPlanReview || !slices.Equal(agreement.DeliveryPlan.ApprovedVersions, []int{1}) {
		t.Fatalf("single version approval did not remain partial: %+v", agreement)
	}
	call("PUT", review, `{"revision":1,"decision":"request_changes","comments":[{"version":2,"comment":"Specify the files"}]}`, seeker, http.StatusOK, &agreement)
	if agreement.Status != entities.AwaitingWorkPlan || len(agreement.DeliveryPlan.Comments) != 1 {
		t.Fatalf("change request did not reach the employer: %+v", agreement)
	}
	call("GET", employerPath, "", employer, http.StatusOK, &agreement)
	if !slices.ContainsFunc(agreement.Actions, func(action shared.WorkActionResponse) bool { return action.Path == employerPath+"/delivery-plan" }) {
		t.Fatalf("employer cannot find the contract plan action: %+v", agreement.Actions)
	}
	negotiated := slices.Clone(versions)
	negotiated[1].Description = "Editable Figma files"
	negotiatedAmount := int64(160_000)
	revision, err := json.Marshal(entities.WorkPlanInput{
		BaseRevision: 1, Versions: negotiated,
		PostingTerms: &entities.WorkPlanPostingTerms{AmountToman: &negotiatedAmount},
	})
	if err != nil {
		t.Fatal(err)
	}
	call("PUT", employerPath+"/delivery-plan", string(revision), employer, http.StatusOK, nil)
	call("PUT", employerPath+"/delivery-plan", string(revision), employer, http.StatusConflict, nil)
	publicPath := fmt.Sprintf("/v1/opportunities/%d", draft.ID)
	var public struct {
		Status  string                     `json:"status"`
		Details entities.JobPostingDetails `json:"details"`
	}
	call("GET", publicPath, "", "", http.StatusOK, &public)
	if public.Details.BudgetToman != 150_000 || public.Details.Versions[1].Description != "Design with source files" {
		t.Fatalf("contract edit leaked to the public posting: %+v", public.Details)
	}
	versions[1].Description = "Public posting edit"
	details["expected_output"] = "Independently edited public scope"
	call("PUT", postingPath, encode(), employer, http.StatusNoContent, nil)
	call("GET", publicPath, "", "", http.StatusOK, &public)
	if public.Details.Versions[1].Description != "Public posting edit" {
		t.Fatalf("public posting was not updated independently: %+v", public.Details)
	}
	agreement = shared.WorkAgreementResponse{}
	call("GET", seekerPath, "", seeker, http.StatusOK, &agreement)
	if agreement.DeliveryPlan.Revision != 2 || agreement.Terms.AmountToman != 160_000 || agreement.ExpectedOutput != "A complete design" ||
		len(agreement.DeliveryPlan.ApprovedVersions) != 0 || agreement.DeliveryPlan.Versions[1].Description != "Editable Figma files" {
		t.Fatalf("edit did not refresh the agreement revision: %+v", agreement)
	}
	call("PUT", review, `{"revision":1,"decision":"approve"}`, seeker, http.StatusConflict, nil)
	call("PUT", review, `{"revision":2,"decision":"approve","version":2}`, seeker, http.StatusOK, nil)
	call("PUT", review, `{"revision":2,"decision":"approve","version":1}`, seeker, http.StatusOK, &agreement)
	if agreement.Status != entities.AwaitingWorkFinalApproval {
		t.Fatalf("all versions approved without advancing to final approval: %+v", agreement)
	}

	call("PUT", seekerPath+"/final-approval", `{"revision":2,"accepted":true}`, seeker, http.StatusOK, nil)
	call("PUT", employerPath+"/final-approval", `{"revision":2,"accepted":true}`, employer, http.StatusOK, &agreement)
	if agreement.Status != entities.AwaitingWorkFunding || !strings.Contains(agreement.CollaborationPath, "/work-collaborations/") {
		t.Fatalf("final approvals did not start collaboration: %+v", agreement)
	}

	call("GET", publicPath, "", "", http.StatusOK, &public)
	if public.Status != "published" || public.Details.BudgetToman != 150_000 || public.Details.Versions[1].Description != "Public posting edit" {
		t.Fatalf("approval published the contract revision before funding: %+v", public)
	}
	seedFinanceEmployerBalance(t, tx, employerID, 160_000)
	call("POST", fmt.Sprintf("/v1/employer/finance/contracts/%d/fund", app.ContractID), "", employer, http.StatusOK, nil)
	call("GET", publicPath, "", "", http.StatusOK, &public)
	if public.Status != "closed" || public.Details.BudgetToman != 160_000 || public.Details.Versions[1].Description != "Editable Figma files" ||
		public.Details.ExpectedOutput != "Independently edited public scope" {
		t.Fatalf("funding did not merge only the agreed plan fields: %+v", public)
	}

	delete(details, "versions")
	details["expected_output"] = "One final handoff"
	seedFinanceEmployerBalance(t, tx, employerID, entities.JobPostingPublicationFeeToman)
	call("POST", postings+"/drafts", encode(), employer, http.StatusCreated, &draft)
	call("POST", fmt.Sprintf("%s/%d/publish", postings, draft.ID), "", employer, http.StatusOK, &receipt)
	single := selectDraft(receipt.ID)
	call("GET", fmt.Sprintf("/v1/job-seekers/work-agreements/%d", single.ContractID), "", seeker, http.StatusOK, &agreement)
	plan := agreement.DeliveryPlan
	if len(plan.Versions) != 1 || plan.Versions[0].Description != "One final handoff" ||
		plan.Versions[0].PaymentPercent != 100 || plan.Versions[0].DeliveryDate != end {
		t.Fatalf("single delivery not derived from posting: %+v", plan)
	}
}
