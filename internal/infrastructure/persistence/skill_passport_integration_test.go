package persistence_test

import (
	"bytes"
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
	contract := func(kind entities.JobPostingType, status entities.WorkAgreementStatus) uint64 {
		t.Helper()
		terms := entities.JobPostingDetails{OpportunityType: kind, DeliveryDeadline: end.Format(time.DateOnly)}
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
	workID := contract(entities.WorkPosting, entities.AgreementCompleted)
	contract(entities.InternshipPosting, entities.AgreementCompleted)
	contract(entities.WorkPosting, entities.AgreementSeekerRejected)
	save(&models.AgreementWorkflowRow{
		ContractID: workID,
		State: entities.AgreementWorkflow{
			Deliveries: []entities.AgreementDelivery{{ID: 1, Decision: "request_revision"}, {ID: 2, Decision: "approve"}},
			Ratings:    []entities.AgreementRating{{Role: enums.RoleJobSeeker, Score: 2}, {Role: enums.RoleIndividualEmployer, Score: 5}},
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
