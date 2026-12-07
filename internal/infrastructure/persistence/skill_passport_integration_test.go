package persistence_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"zedlancer/backend/internal/application/service"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/infrastructure/media"
	"zedlancer/backend/internal/infrastructure/persistence"
	"zedlancer/backend/internal/infrastructure/persistence/models"
	"zedlancer/backend/internal/infrastructure/persistence/repositories/postgres"
	"zedlancer/backend/internal/infrastructure/security"
	"zedlancer/backend/internal/presentation/controllers/v1/job_seeker"
	"zedlancer/backend/internal/presentation/routes"
	"zedlancer/backend/wire"
)

func TestPostgresSkillPassport(t *testing.T) {
	if os.Getenv("RUN_POSTGRES_INTEGRATION") != "1" {
		t.Skip("set RUN_POSTGRES_INTEGRATION=1")
	}
	if err := godotenv.Load("../../../.env"); err != nil {
		t.Fatal(err)
	}
	tx := persistence.NewPostgresDatabase().Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	t.Cleanup(func() { tx.Rollback() })
	save := func(row any) {
		t.Helper()
		if err := tx.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	seeker := func() uint64 {
		t.Helper()
		phone, national, err := fixtureIdentity()
		if err != nil {
			t.Fatal(err)
		}
		row := models.JobSeekerModel{Phone: phone, NationalCode: national, FirstName: "Test", LastName: "Seeker",
			BirthDate: "1380/01/01", City: "تهران", Gender: "male", PhoneVerifiedAt: now, Interests: []enums.Interest{}}
		save(&row)
		return row.ID
	}
	seekerID, otherID := seeker(), seeker()
	employer := models.EmployerModel{Type: enums.EmployerIndividual}
	save(&employer)
	tehran, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	local := now.In(tehran)
	end := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, tehran).AddDate(0, 0, -2)
	start := end.AddDate(0, 0, -7)
	contract := func(kind entities.JobPostingType, status entities.WorkAgreementStatus, skills ...string) uint64 {
		t.Helper()
		terms := entities.JobPostingDetails{OpportunityType: kind, DeliveryDeadline: end.Format(time.DateOnly), Skills: skills}
		if kind == entities.WorkPosting {
			hours := 28
			terms.AgreedHours = &hours
		} else {
			terms.Internship = &entities.InternshipTerms{HoursPerWeek: 14}
		}
		encoded, err := json.Marshal(terms)
		if err != nil {
			t.Fatal(err)
		}
		posting := models.JobPostingModel{EmployerID: employer.ID, Title: "Project", Details: encoded, Status: "published"}
		save(&posting)
		application := models.JobApplicationModel{JobPostingID: posting.ID, JobSeekerID: seekerID, Status: entities.JobApplicationSelected}
		save(&application)
		agreement := models.WorkAgreementRow{JobPostingID: posting.ID, JobApplicationID: application.ID, EmployerID: employer.ID,
			JobSeekerID: seekerID, Title: "Agreed project title", Status: status, Terms: encoded, OpportunityType: kind, StartsAt: start, EndsAt: &end}
		save(&agreement)
		return agreement.ID
	}
	workID := contract(entities.WorkPosting, entities.AgreementCompleted, "طراحی پست", "طراحي‌پست")
	internshipID := contract(entities.InternshipPosting, entities.AgreementCompleted, "طراحی پست", "ایلوستریتور")
	contract(entities.WorkPosting, entities.AgreementSeekerRejected, "طراحی پست", "فروش")
	if err := tx.Model(&models.JobSeekerModel{}).Where("id = ?", seekerID).
		Select("Skills").Updates(&models.JobSeekerModel{Skills: []string{"طراحی پست", "موشن گرافیک"}}).Error; err != nil {
		t.Fatal(err)
	}
	save(&models.AgreementWorkflowRow{
		ContractID: workID,
		State: entities.AgreementWorkflow{
			Deliveries: []entities.AgreementDelivery{{ID: 1, Decision: "request_revision"}, {ID: 2, Decision: "approve", CreatedAt: end.AddDate(0, 0, -1)}},
			Changes: []entities.AgreementChangeRequest{{
				Status: "approved", PreviousTerms: entities.AgreementTerms{DeliveryDeadline: end.AddDate(0, 0, -2).Format(time.DateOnly)},
				Terms: entities.AgreementTerms{DeliveryDeadline: end.Format(time.DateOnly)},
			}},
			Ratings: []entities.AgreementRating{{Role: enums.RoleJobSeeker, Score: 2}, {Role: enums.RoleIndividualEmployer, Score: 5, Comment: "تحویل دقیق", CreatedAt: now}},
		},
		Files: map[uint64][]entities.JobPostingAttachment{
			1: {{Name: "draft.pdf", Key: "draft"}},
			2: {{Name: "final.pdf", Key: "final", ContentType: "application/pdf"}},
		},
	})
	storage := &employerTestStorage{objects: map[string][]byte{"final": []byte("final delivery")}}
	tokens, err := security.NewJWTManager("skill-passport-test-secret-at-least-32-bytes", "test", "test", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	auth := service.NewJobSeekerAuthService(persistence.NewUnitOfWork(tx), nil, tokens)
	bearer := func(id uint64) string {
		t.Helper()
		token, err := tokens.IssueJobSeekerAccessToken(id, 0)
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + token.Value
	}
	owner, other := bearer(seekerID), bearer(otherID)
	passport := service.NewSkillPassportService(postgres.NewSkillPassportRepository(tx), storage, media.NewValidator())
	gin.SetMode(gin.TestMode)
	router := gin.New()
	routes.SetUpRoutes(router, &wire.Application{JobSeekerAuthService: auth, Controllers: &wire.Controllers{
		GeneralControllers: &wire.GeneralControllers{SkillPassportController: jobseeker.NewSkillPassportController(passport)},
	}})
	const base = "/v1/job-seekers/me/skill-passport"
	call := func(method, path, body, auth string, status int, out any) {
		t.Helper()
		response := callAPI(router, method, base+path, body, auth)
		if response.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		if out != nil {
			if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	call(http.MethodGet, "/activity", "", "", 401, nil)
	call(http.MethodPut, "/about-me", `{"about_me":"  طراح  "}`, owner, 204, nil)
	var about map[string]string
	call(http.MethodGet, "/about-me", "", owner, 200, &about)
	if about["about_me"] != "طراح" {
		t.Fatalf("unexpected About Me: %v", about)
	}
	call(http.MethodPut, "/about-me", `{"about_me":""}`, owner, 204, nil)

	var activity entities.PassportActivity
	call(http.MethodGet, "/activity", "", owner, 200, &activity)
	if len(activity.Months) != 12 || activity.WorkHours != 28 || activity.InternshipHours != 14 {
		t.Fatalf("unexpected activity: %+v", activity)
	}
	var history entities.PassportCollaborationPage
	call(http.MethodGet, "/collaborations?limit=1&offset=1", "", owner, 200, &history)
	if history.Total != 2 || len(history.Items) != 1 {
		t.Fatalf("unexpected collaboration page: %+v", history)
	}
	card := history.Items[0]
	if card.ContractID != workID || card.Rating == nil || *card.Rating != 5 || card.RevisionCount != 1 ||
		card.ExtensionCount != 1 || card.DurationDays == nil || *card.DurationDays != 7 ||
		card.DeliveryDelayDays == nil || *card.DeliveryDelayDays != -1 {
		t.Fatalf("unexpected collaboration: %+v", card)
	}
	call(http.MethodGet, "/collaborations", "", other, 200, &history)
	if history.Total != 0 || history.Items == nil || len(history.Items) != 0 {
		t.Fatalf("other seeker's collaborations: %+v", history)
	}
	var reviews entities.PassportEmployerReviewPage
	call(http.MethodGet, "/employer-reviews", "", "", 401, nil)
	call(http.MethodGet, "/employer-reviews", "", owner, 200, &reviews)
	if reviews.Total != 1 || len(reviews.Items) != 1 || reviews.Items[0].ContractID != workID ||
		reviews.Items[0].Score != 5 || reviews.Items[0].Comment != "تحویل دقیق" || reviews.Items[0].CreatedAt.IsZero() {
		t.Fatalf("unexpected employer reviews: %+v", reviews)
	}
	call(http.MethodGet, "/employer-reviews", "", other, 200, &reviews)
	if reviews.Total != 0 || reviews.Items == nil || len(reviews.Items) != 0 {
		t.Fatalf("other seeker's employer reviews: %+v", reviews)
	}

	var passportSkills struct {
		Skills []entities.PassportSkill `json:"skills"`
	}
	call(http.MethodGet, "/skills", "", "", 401, nil)
	call(http.MethodGet, "/skills", "", other, 200, &passportSkills)
	if passportSkills.Skills == nil || len(passportSkills.Skills) != 0 {
		t.Fatalf("other seeker's skills: %+v", passportSkills)
	}
	call(http.MethodGet, "/skills", "", owner, 200, &passportSkills)
	if len(passportSkills.Skills) != 2 {
		t.Fatalf("unexpected skills: %+v", passportSkills)
	}
	verified, unrated := passportSkills.Skills[0], passportSkills.Skills[1]
	if verified.Name != "طراحی پست" || verified.Source != "verified" || verified.CollaborationCount != 2 ||
		verified.AverageRating == nil || *verified.AverageRating != 5 || verified.LastCollaborationStartedOn != start.Format(time.DateOnly) {
		t.Fatalf("unexpected verified skill: %+v", verified)
	}
	if unrated.Name != "ایلوستریتور" || unrated.Source != "verified" || unrated.CollaborationCount != 1 || unrated.AverageRating != nil {
		t.Fatalf("unexpected unrated skill: %+v", unrated)
	}
	save(&models.AgreementWorkflowRow{ContractID: internshipID, State: entities.AgreementWorkflow{
		Ratings: []entities.AgreementRating{{Role: enums.RoleLegalEmployer, Score: 4, CreatedAt: now}},
	}})
	call(http.MethodGet, "/skills", "", owner, 200, &passportSkills)
	if average := passportSkills.Skills[0].AverageRating; average == nil || *average != 4.5 {
		t.Fatalf("unexpected average after second employer rating: %+v", passportSkills.Skills[0])
	}

	// Verify employer rankings against the same agreement evidence used by the passport.
	matchPosting := models.JobPostingModel{EmployerID: employer.ID, Title: "Match",
		Details: json.RawMessage(`{"skills":["طراحي‌پست","ایلوستریتور","موشن گرافیک"]}`)}
	save(&matchPosting)
	for _, id := range []uint64{seekerID, otherID} {
		save(&models.JobApplicationModel{JobPostingID: matchPosting.ID, JobSeekerID: id, Status: entities.JobApplicationPending})
	}
	applications := postgres.NewJobApplicationRepository(tx)
	filter := entities.JobApplicationFilters{JobPostingID: matchPosting.ID, Sort: "best_match", Limit: 10}
	ranking, err := applications.ListOwned(context.Background(), employer.ID, filter)
	if err != nil {
		t.Fatal(err)
	}
	if len(ranking.Data) != 2 || ranking.Data[0].JobSeekerID != seekerID ||
		ranking.Data[0].MatchPercent == nil || *ranking.Data[0].MatchPercent != 87 ||
		ranking.Data[1].MatchPercent == nil || *ranking.Data[1].MatchPercent != 0 {
		t.Fatalf("unexpected match ranking: %+v", ranking.Data)
	}
	if err := tx.Model(&models.JobSeekerModel{}).Where("id = ?", otherID).
		Select("Skills").Updates(&models.JobSeekerModel{Skills: []string{"موشن گرافیک"}}).Error; err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint64{workID, internshipID} {
		var original models.WorkAgreementRow
		if err := tx.Take(&original, id).Error; err != nil {
			t.Fatal(err)
		}
		application := models.JobApplicationModel{JobPostingID: original.JobPostingID, JobSeekerID: otherID, Status: entities.JobApplicationSelected}
		save(&application)
		agreement := models.WorkAgreementRow{JobPostingID: original.JobPostingID, JobApplicationID: application.ID, EmployerID: employer.ID,
			JobSeekerID: otherID, Title: original.Title, Terms: original.Terms, StartsAt: original.StartsAt, EndsAt: original.EndsAt,
			Status: entities.AgreementCompleted, OpportunityType: original.OpportunityType}
		save(&agreement)
		save(&models.AgreementWorkflowRow{ContractID: agreement.ID, State: entities.AgreementWorkflow{
			Ratings: []entities.AgreementRating{{Role: enums.RoleIndividualEmployer, Score: 3, CreatedAt: now}},
		}})
	}
	ranking, err = applications.ListOwned(context.Background(), employer.ID, filter)
	if err != nil {
		t.Fatal(err)
	}
	if len(ranking.Data) != 2 || ranking.Data[0].JobSeekerID != seekerID ||
		ranking.Data[1].MatchPercent == nil || *ranking.Data[1].MatchPercent != 87 {
		t.Fatalf("unexpected ranking for applicants with equal match scores: %+v", ranking.Data)
	}
	if err := tx.Model(&matchPosting).Update("details", json.RawMessage(`{"skills":[]}`)).Error; err != nil {
		t.Fatal(err)
	}
	ranking, err = applications.ListOwned(context.Background(), employer.ID, filter)
	if err != nil {
		t.Fatal(err)
	}
	if len(ranking.Data) != 2 || ranking.Data[0].MatchPercent != nil || ranking.Data[1].MatchPercent != nil {
		t.Fatalf("expected null scores for a posting without skills: %+v", ranking.Data)
	}

	var projects []entities.PassportProject
	call(http.MethodGet, "/projects", "", owner, 200, &projects)
	if len(projects) != 2 || projects[1].ContractID != workID {
		t.Fatalf("unexpected projects: %+v", projects)
	}
	projectPath := fmt.Sprintf("/projects/%d", workID)
	call(http.MethodGet, projectPath, "", other, 404, nil)
	var preview entities.PassportProjectDetail
	call(http.MethodGet, projectPath, "", owner, 200, &preview)
	if preview.Rating == nil || *preview.Rating != 5 || len(preview.Files) != 1 || preview.Files[0].Name != "final.pdf" {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	projectInput := fmt.Sprintf(`{"contract_id":%d,"description":"نتیجهٔ پروژه"}`, workID)
	var linked entities.PassportPortfolioItem
	call(http.MethodPost, "/portfolio/project", projectInput, owner, 201, &linked)
	call(http.MethodPost, "/portfolio/project", projectInput, owner, 409, nil)
	linkedPath := fmt.Sprintf("/portfolio/%d", linked.ID)
	call(http.MethodPatch, linkedPath+"/description", `{"description":"ویرایش"}`, owner, 204, nil)

	var personal entities.PassportPortfolioItem
	response := passportMultipart(t, router, http.MethodPost, base+"/portfolio/personal", owner, "نمونهٔ شخصی", "sample.pdf")
	if response.Code != 201 {
		t.Fatalf("upload: %d %s", response.Code, response.Body)
	}
	if err := json.Unmarshal(response.Body.Bytes(), &personal); err != nil {
		t.Fatal(err)
	}
	personalPath := fmt.Sprintf("/portfolio/%d", personal.ID)
	response = passportMultipart(t, router, http.MethodPut, base+personalPath, owner, "نمونهٔ جدید", "replacement.pdf")
	if response.Code != 204 || len(storage.objects) != 2 {
		t.Fatalf("replace: %d %s, stored objects: %d", response.Code, response.Body, len(storage.objects))
	}
	var portfolio entities.PassportPortfolioList
	call(http.MethodGet, "/portfolio?limit=1", "", owner, 200, &portfolio)
	if portfolio.PersonalCount != 1 || portfolio.ProjectCount != 1 || len(portfolio.Items) != 1 ||
		len(portfolio.Items[0].Skills) != 2 || portfolio.Items[0].Files[0].Name != "replacement.pdf" {
		t.Fatalf("unexpected portfolio: %+v", portfolio)
	}
	call(http.MethodDelete, personalPath, "", other, 404, nil)
	call(http.MethodDelete, personalPath, "", owner, 204, nil)
	call(http.MethodDelete, linkedPath, "", owner, 204, nil)
	if len(storage.objects) != 1 || storage.objects["final"] == nil {
		t.Fatalf("unexpected remaining files: %v", storage.objects)
	}
}

func passportMultipart(t *testing.T, handler http.Handler, method, path, auth, title, filename string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, field := range [][2]string{{"title", title}, {"description", "توضیحات"}, {"skills", "طراحی"}, {"skills", "فتوشاپ"}} {
		if err := writer.WriteField(field[0], field[1]); err != nil {
			t.Fatal(err)
		}
	}
	file, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("%PDF-1.4\n%%EOF")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(method, path, &body)
	request.Header.Set("Authorization", auth)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
