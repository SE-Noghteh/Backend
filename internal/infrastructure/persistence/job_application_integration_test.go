package persistence_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/infrastructure/persistence/models"
	"zedlancer/backend/internal/infrastructure/security"
)

func checkJobApplications(t *testing.T, tx *gorm.DB, router http.Handler, tokens *security.JWTManager, seeker, otherSeeker string, individualID, legalID, workID, internshipID, expiredID, draftID uint64) {
	t.Helper()
	bearer := func(id uint64, role enums.AccountRole) string {
		t.Helper()
		token, err := tokens.IssueEmployerAccessToken(id, role, 0)
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + token.Value
	}
	individual := bearer(individualID, enums.RoleIndividualEmployer)
	legal := bearer(legalID, enums.RoleLegalEmployer)

	request := func(method, path, body, auth string, want int) []byte {
		t.Helper()
		r := callAPI(router, method, path, body, auth)
		if r.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, r.Code, want, r.Body)
		}
		return r.Body.Bytes()
	}
	submit := func(id uint64, body, auth string, want int) []byte {
		t.Helper()
		return request(http.MethodPost, fmt.Sprintf("/v1/job-seekers/opportunities/%d/applications", id), body, auth, want)
	}
	application := func(body []byte, want entities.JobApplicationStatus) entities.JobApplication {
		t.Helper()
		var result entities.JobApplication
		if err := json.Unmarshal(body, &result); err != nil || result.ID == 0 || result.Status != want {
			t.Fatalf("unexpected application: %s (%v)", body, err)
		}
		return result
	}
	const applicationsPath = "/v1/employer/applications"
	list := func(query, auth string, wantTotal int64) entities.JobApplicationPage {
		t.Helper()
		body := request(http.MethodGet, applicationsPath+query, "", auth, http.StatusOK)
		var result entities.JobApplicationPage
		if err := json.Unmarshal(body, &result); err != nil || result.Total != wantTotal || result.Data == nil {
			t.Fatalf("unexpected application list: %s (%v)", body, err)
		}
		return result
	}
	decide := func(id uint64, body, auth string, want int) []byte {
		t.Helper()
		return request(http.MethodPut, fmt.Sprintf("%s/%d/decision", applicationsPath, id), body, auth, want)
	}

	submit(workID, "", "", http.StatusUnauthorized)
	submit(workID, "", individual, http.StatusUnauthorized)
	submit(draftID, "", seeker, http.StatusNotFound)
	submit(expiredID, "", seeker, http.StatusConflict)
	work := application(submit(workID, `{"message":"  علاقه‌مند به همکاری هستم  "}`, seeker, http.StatusCreated), entities.JobApplicationPending)
	internship := application(submit(internshipID, "", seeker, http.StatusCreated), entities.JobApplicationPending)
	submit(workID, "", seeker, http.StatusConflict)
	if work.Message != "علاقه‌مند به همکاری هستم" || internship.Message != "" || work.JobSeekerID != internship.JobSeekerID {
		t.Fatalf("unexpected applications: %+v, %+v", work, internship)
	}

	const seekerApplicationsPath = "/v1/job-seekers/applications"
	workPath := fmt.Sprintf("%s/%d", seekerApplicationsPath, work.ID)
	internshipPath := fmt.Sprintf("%s/%d", seekerApplicationsPath, internship.ID)
	seekerList := func(query, auth string, total int64, ids ...uint64) {
		t.Helper()
		body := request(http.MethodGet, seekerApplicationsPath+query, "", auth, http.StatusOK)
		var result entities.JobSeekerJobApplicationPage
		if err := json.Unmarshal(body, &result); err != nil || result.Total != total || result.Data == nil || len(result.Data) != len(ids) {
			t.Fatalf("unexpected job seeker applications: %s (%v)", body, err)
		}
		for i, id := range ids {
			if result.Data[i].ID != id || result.Data[i].JobPostingTitle == "" {
				t.Fatalf("unexpected job seeker application at index %d: %+v", i, result.Data[i])
			}
		}
	}
	request(http.MethodGet, seekerApplicationsPath, "", "", http.StatusUnauthorized)
	request(http.MethodGet, workPath, "", individual, http.StatusUnauthorized)
	request(http.MethodGet, workPath, "", otherSeeker, http.StatusNotFound)
	request(http.MethodGet, seekerApplicationsPath+"/0", "", seeker, http.StatusBadRequest)
	request(http.MethodGet, seekerApplicationsPath+"?status=invalid", "", seeker, http.StatusBadRequest)
	seekerList("", otherSeeker, 0)
	seekerList("", seeker, 2, internship.ID, work.ID)
	seekerList("?status=pending&limit=1&offset=1", seeker, 2, work.ID)
	seekerList(fmt.Sprintf("?job_posting_id=%d", workID), seeker, 1, work.ID)
	pending := application(request(http.MethodGet, workPath, "", seeker, http.StatusOK), entities.JobApplicationPending)
	if pending.ID != work.ID || pending.Message != work.Message || pending.ContractID != 0 {
		t.Fatalf("unexpected pending application: %+v", pending)
	}

	request(http.MethodGet, applicationsPath, "", seeker, http.StatusUnauthorized)
	list(fmt.Sprintf("?job_posting_id=%d", workID), legal, 0)
	page := list("?status=pending", individual, 1)
	if len(page.Data) != 1 || page.Data[0].ID != work.ID || page.Data[0].JobPostingTitle == "" || page.Data[0].FirstName != "Test" {
		t.Fatalf("unexpected owned application page: %+v", page)
	}
	list("?status=pending&limit=1&offset=1", individual, 1)

	var posting models.JobPostingModel
	if err := tx.Take(&posting, workID).Error; err != nil {
		t.Fatal(err)
	}
	var terms entities.JobPostingDetails
	if err := json.Unmarshal(posting.Details, &terms); err != nil || len(terms.Skills) == 0 {
		t.Fatalf("unexpected posting terms: %s (%v)", posting.Details, err)
	}
	profile, err := json.Marshal(map[string][]string{"skills": terms.Skills})
	if err != nil {
		t.Fatal(err)
	}
	request(http.MethodPut, "/v1/job-seekers/me/skills", string(profile), seeker, http.StatusNoContent)
	for _, item := range []models.SkillPassportPortfolioRow{
		{JobSeekerID: work.JobSeekerID, Title: "Related portfolio", Skills: terms.Skills[:1]},
		{JobSeekerID: work.JobSeekerID, Title: "Unrelated portfolio", Skills: []string{"Unrelated skill"}},
	} {
		if err := tx.Create(&item).Error; err != nil {
			t.Fatal(err)
		}
	}
	applicantPath := fmt.Sprintf("%s/%d", applicationsPath, work.ID)
	for _, suffix := range []string{"", "/resume", "/portfolio"} {
		request(http.MethodGet, applicantPath+suffix, "", legal, http.StatusNotFound)
		request(http.MethodGet, applicantPath+suffix, "", seeker, http.StatusUnauthorized)
	}
	var details entities.EmployerApplicantApplication
	body := request(http.MethodGet, applicantPath, "", individual, http.StatusOK)
	if err := json.Unmarshal(body, &details); err != nil || details.ID != work.ID || details.Message != work.Message ||
		details.MatchPercent == nil || *details.MatchPercent != 60 || len(details.MatchedSkills) != len(terms.Skills) ||
		details.RelatedPortfolio.Total != 1 || len(details.RelatedPortfolio.Items) != 1 || details.RelatedPortfolio.Items[0].Title != "Related portfolio" {
		t.Fatalf("unexpected application detail: %s (%v)", body, err)
	}
	var resume entities.EmployerApplicantResume
	body = request(http.MethodGet, applicantPath+"/resume", "", individual, http.StatusOK)
	if err := json.Unmarshal(body, &resume); err != nil || resume.CompletedCollaborations != 0 ||
		resume.AverageRating != nil || resume.OnTimeDeliveryPercent != nil || len(resume.ProfileSkills) != len(terms.Skills) ||
		strings.Contains(string(body), "national_code") || strings.Contains(string(body), "verification_video") {
		t.Fatalf("unexpected applicant resume: %s (%v)", body, err)
	}
	var portfolio entities.PassportPortfolioList
	body = request(http.MethodGet, applicantPath+"/portfolio?limit=1", "", individual, http.StatusOK)
	if err := json.Unmarshal(body, &portfolio); err != nil || portfolio.PersonalCount != 2 || len(portfolio.Items) != 1 ||
		portfolio.Items[0].Title != "Unrelated portfolio" {
		t.Fatalf("unexpected applicant portfolio: %s (%v)", body, err)
	}

	decide(work.ID, `{"decision":"approve"}`, legal, http.StatusNotFound)
	decide(work.ID, `{"decision":"approve"}`, seeker, http.StatusUnauthorized)
	decide(work.ID, `{"decision":"pending"}`, individual, http.StatusBadRequest)
	approved := application(decide(work.ID, `{"decision":"approve"}`, individual, http.StatusOK), entities.JobApplicationNegotiating)
	retried := application(decide(work.ID, `{"decision":"approve"}`, individual, http.StatusOK), entities.JobApplicationNegotiating)
	if !approved.UpdatedAt.Equal(retried.UpdatedAt) || approved.UpdatedAt.Before(work.UpdatedAt) {
		t.Fatalf("unexpected transition timestamps: %v, %v, %v", work.UpdatedAt, approved.UpdatedAt, retried.UpdatedAt)
	}
	decide(work.ID, `{"decision":"reject"}`, individual, http.StatusConflict)
	application(decide(internship.ID, `{"decision":"reject"}`, legal, http.StatusOK), entities.JobApplicationRejected)
	list("?status=pending", individual, 0)
	list("?status=negotiating", individual, 1)
	list("?status=rejected", legal, 1)
	seekerList("?status=pending", seeker, 0)
	seekerList("?status=rejected", seeker, 1, internship.ID)
	negotiating := application(request(http.MethodGet, workPath, "", seeker, http.StatusOK), entities.JobApplicationNegotiating)
	if negotiating.ContractID == 0 || negotiating.ContractID != approved.ContractID || negotiating.ContractStatus != approved.ContractStatus {
		t.Fatalf("unexpected linked contract: %+v", negotiating)
	}
	application(request(http.MethodGet, internshipPath, "", seeker, http.StatusOK), entities.JobApplicationRejected)
}
