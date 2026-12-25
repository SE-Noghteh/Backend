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
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gorm.io/gorm"

	"zedlancer/backend/internal/application/service"
	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/valueobjects"
	"zedlancer/backend/internal/infrastructure/persistence"
	"zedlancer/backend/internal/infrastructure/persistence/models"
	"zedlancer/backend/internal/infrastructure/security"
	adminapi "zedlancer/backend/internal/presentation/controllers/v1/admin"
	employerapi "zedlancer/backend/internal/presentation/controllers/v1/employer"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/internal/presentation/routes"
	"zedlancer/backend/wire"
)

func TestPostgresSignupCorrectionLifecycle(t *testing.T) {
	if os.Getenv("RUN_POSTGRES_INTEGRATION") != "1" {
		t.Skip("set RUN_POSTGRES_INTEGRATION=1")
	}
	if err := godotenv.Load("../../../.env"); err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("rollback signup review fixtures")
	err := persistence.NewPostgresDatabase().Transaction(func(tx *gorm.DB) error {
		ctx := context.Background()
		uow := persistence.NewUnitOfWork(tx)
		hasher, err := security.NewBcryptPasswordHasher()
		if err != nil {
			return err
		}
		tokens, err := security.NewJWTManager("signup-review-integration-secret-at-least-32-bytes", "test", "test", time.Hour)
		if err != nil {
			return err
		}
		phone, nationalCode, err := fixtureIdentity()
		if err != nil {
			return err
		}
		hash, err := hasher.Hash("CorrectionTest123!")
		if err != nil {
			return err
		}
		username := "signup-review-" + phone
		if err := tx.Create(&models.AdminModel{Username: username, Password: hash}).Error; err != nil {
			return err
		}
		adminToken, err := tokens.IssueAdminAccessToken(username)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		birth, err := valueobjects.JalaliFromGregorian(now.AddDate(-20, 0, 0))
		if err != nil {
			return err
		}
		storage := &employerTestStorage{objects: make(map[string][]byte)}
		document := func(name string) valueobjects.StoredObject {
			storage.objects[name] = []byte("media")
			return valueobjects.StoredObject{Key: name, ContentType: "image/png", Size: 5}
		}
		seekerDoc, parentDoc := document("seeker"), document("parent")
		seeker := &entities.JobSeeker{
			FirstName: "Test", LastName: "Seeker", NationalCode: nationalCode,
			Province: enums.ProvinceTehran, City: enums.CityTehran, Address: "Address", PostalCode: "0123456789",
			BirthDate: birth, Gender: enums.GenderMale, Interests: []enums.Interest{enums.InterestDesign},
			Phone: phone, PasswordHash: hash, PhoneVerifiedAt: now, CreatedAt: now,
			IdentityDocument: &seekerDoc, VerificationVideo: new(document("seeker-video")),
		}
		parent := &entities.Parent{
			FirstName: "Test", LastName: "Parent", Relationship: "father", Phone: phone, PasswordHash: hash,
			IdentityDocument: &parentDoc, ConsentVideo: new(document("parent-video")), ConsentAcceptedAt: now, PhoneVerifiedAt: now, CreatedAt: now,
		}
		individualDoc, legalDoc := document("individual"), document("legal")
		individual := &entities.IndividualEmployer{
			FirstName: "Test", LastName: "Employer", FatherName: "Name", NationalCode: nationalCode,
			BirthDate: birth, Gender: enums.GenderMale, Province: enums.ProvinceTehran, City: enums.CityTehran, Address: "Address",
			PostalCode: "0123456789", Phone: phone, PasswordHash: hash, PhoneVerifiedAt: now, CreatedAt: now,
			IdentityDocument: individualDoc, VerificationVideo: document("individual-video"),
		}
		legal := &entities.LegalEmployer{
			CompanyName: "Company", LegalEntityType: "limited_liability", CompanyNationalID: "1" + nationalCode,
			RegistrationNumber: "1", EconomicCode: "123456789012", RepresentativeFirstName: "Test", RepresentativeLastName: "Employer",
			RepresentativeNationalCode: nationalCode, RepresentativePosition: "ceo", RepresentativeGender: enums.GenderMale,
			Province: enums.ProvinceTehran, City: enums.CityTehran, Address: "Address", PostalCode: "0123456789",
			Activities: []enums.Interest{enums.InterestDesign}, Phone: phone, PasswordHash: hash, PhoneVerifiedAt: now, CreatedAt: now,
			EstablishmentDocument: document("legal-establishment"), IdentityDocument: legalDoc, VerificationVideo: document("legal-video"),
		}
		factory := uow.Factory()
		if err := factory.ParentRepository().Create(ctx, parent); err != nil {
			return err
		}
		seeker.ParentID, seeker.ParentRelationship = &parent.ID, parent.Relationship
		if err := factory.JobSeekerRepository().Create(ctx, seeker); err != nil {
			return err
		}
		if err := factory.EmployerRepository().CreateIndividual(ctx, individual); err != nil {
			return err
		}
		if err := factory.EmployerRepository().CreateLegal(ctx, legal); err != nil {
			return err
		}
		gin.SetMode(gin.TestMode)
		router := gin.New()
		admin := service.NewAdminService(uow, hasher, tokens, storage)
		review := service.NewSignupReviewService(uow, tokens, hasher, storage, parentIntegrationMedia{})
		legalService := service.NewLegalEmployerService(uow, nil, hasher, tokens, storage, nil)
		routes.SetUpRoutes(router, &wire.Application{
			AdminService: admin,
			Controllers: &wire.Controllers{GeneralControllers: &wire.GeneralControllers{
				AdminController: adminapi.NewAdminController(admin), SignupReviewController: shared.NewSignupReviewController(review),
				LegalEmployerController: employerapi.NewLegalEmployerController(legalService),
			}},
		})
		cases := []struct {
			path, adminPath, code, field, doc string
			role                              enums.AccountRole
			id                                uint64
			approveLast                       bool
		}{
			{"parents", "parents", parent.TrackingCode, "last_name", parentDoc.Key, enums.RoleParent, parent.ID, false},
			{"job-seekers", "job-seekers", seeker.TrackingCode, "last_name", seekerDoc.Key, enums.RoleJobSeeker, seeker.ID, false},
			{"individual-employers", "employers", individual.TrackingCode, "last_name", individualDoc.Key, enums.RoleIndividualEmployer, individual.Employer.ID, false},
			{"legal-employers", "employers", legal.TrackingCode, "company_name", legalDoc.Key, enums.RoleLegalEmployer, legal.Employer.ID, true},
		}
		for _, fixture := range cases {
			t.Run(fixture.path, func(t *testing.T) {
				token, err := tokens.IssueAccessToken(fixture.id, fixture.role)
				if err != nil {
					t.Fatal(err)
				}
				signupPath := "/v1/" + fixture.path + "/signup"
				adminDetailPath := fmt.Sprintf("/v1/admin/%s/%d", fixture.adminPath, fixture.id)
				adminPath := adminDetailPath + "/review"
				adminBearer, userBearer := "Bearer "+adminToken.Value, "Bearer "+token.Value
				readStatus := func() valueobjects.SignupReviewStatus {
					t.Helper()
					request := httptest.NewRequest(http.MethodGet, signupPath+"/status", nil)
					request.Header.Set("X-Signup-Tracking-Code", fixture.code)
					response := httptest.NewRecorder()
					router.ServeHTTP(response, request)
					var status valueobjects.SignupReviewStatus
					if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.TrackingCode != fixture.code {
						t.Fatalf("tracking status: %d %s", response.Code, response.Body)
					}
					return status
				}
				submitForm := func(attempt int, form url.Values, fileFields ...string) *httptest.ResponseRecorder {
					t.Helper()
					var body bytes.Buffer
					writer := multipart.NewWriter(&body)
					if err := writer.WriteField("correction_attempts", fmt.Sprint(attempt)); err != nil {
						t.Fatal(err)
					}
					for name, values := range form {
						for _, value := range values {
							if err := writer.WriteField(name, value); err != nil {
								t.Fatal(err)
							}
						}
					}
					for _, field := range fileFields {
						if field == "" {
							continue
						}
						file, err := writer.CreateFormFile(field, "replacement.png")
						if err != nil {
							t.Fatal(err)
						}
						if _, err := file.Write([]byte("replacement document")); err != nil {
							t.Fatal(err)
						}
					}
					if err := writer.Close(); err != nil {
						t.Fatal(err)
					}
					request := httptest.NewRequest(http.MethodPut, signupPath, &body)
					request.Header.Set("Content-Type", writer.FormDataContentType())
					request.Header.Set("Authorization", userBearer)
					response := httptest.NewRecorder()
					router.ServeHTTP(response, request)
					return response
				}
				submit := func(attempt int, data string, fileFields ...string) *httptest.ResponseRecorder {
					return submitForm(attempt, url.Values{"data": {data}}, fileFields...)
				}
				assertHistory := func(history []valueobjects.SignupCorrectionReview, count int) {
					t.Helper()
					if len(history) != count {
						t.Fatalf("got %d correction reviews, want %d", len(history), count)
					}
					for round, entry := range history {
						wantMessage := fmt.Sprintf("Replace this value in round %d", round)
						if entry.CorrectionAttempts != round || entry.ReviewedAt == nil || entry.ReviewMessage == "" ||
							len(entry.FieldIssues) != 1 || entry.FieldIssues[0].Field != fixture.field || entry.FieldIssues[0].Message != wantMessage {
							t.Fatalf("unexpected correction review: %+v", entry)
						}
					}
				}
				assertStatus := func(want string, attempts int, issues int) {
					t.Helper()
					status := readStatus()
					if status.Status != want || status.CorrectionAttempts != attempts || status.CorrectionsRemaining != 5-attempts || len(status.FieldIssues) != issues {
						t.Fatalf("unexpected status: %+v", status)
					}
					count := attempts
					if want == "needs_correction" || want == "rejected" {
						count++
					}
					assertHistory(status.CorrectionHistory, count)
				}
				documentURL := callAPI(router, http.MethodGet, adminDetailPath+"/documents/identity", "", adminBearer)
				if documentURL.Code != http.StatusOK || !strings.Contains(documentURL.Body.String(), `"expires_in":300`) {
					t.Fatalf("admin document URL: %d %s", documentURL.Code, documentURL.Body)
				}
				for _, path := range []string{signupPath, signupPath + "/status"} {
					if response := callAPI(router, http.MethodGet, path, "", adminBearer); response.Code != http.StatusUnauthorized {
						t.Fatalf("account route accepted admin token: %s %d", path, response.Code)
					}
				}
				if response := callAPI(router, http.MethodGet, signupPath+"/status", "", userBearer); response.Code != http.StatusOK ||
					!strings.Contains(response.Body.String(), fixture.code) {
					t.Fatalf("status with account token: %d %s", response.Code, response.Body)
				}
				invalidCode := httptest.NewRequest(http.MethodGet, signupPath+"/status", nil)
				invalidCode.Header.Set("X-Signup-Tracking-Code", "invalid-tracking-code")
				invalidCodeResponse := httptest.NewRecorder()
				router.ServeHTTP(invalidCodeResponse, invalidCode)
				if invalidCodeResponse.Code != http.StatusNotFound {
					t.Fatalf("invalid tracking code returned %d", invalidCodeResponse.Code)
				}
				if response := submit(0, `{"password":"ExamplePassword123!"}`, ""); response.Code != http.StatusConflict {
					t.Fatalf("correction while pending: %d %s", response.Code, response.Body)
				}
				for _, body := range []string{
					`{"status":"approved","approved":true}`,
					`{"status":"approved"}{}`,
					`{"status":"approved","field_issues":[{"field":"identity_document","message":"Invalid for approval"}]}`,
					`{"status":"rejected","field_issues":[{"field":"phone","message":"Invalid field"}]}`,
					`{"status":"rejected","field_issues":[{"field":"identity_document","message":"First"},{"field":"identity_document","message":"Duplicate"}]}`,
				} {
					if response := callAPI(router, http.MethodPost, adminPath, body, adminBearer); response.Code != http.StatusBadRequest {
						t.Fatalf("invalid admin review %s: %d %s", body, response.Code, response.Body)
					}
				}
				assertStatus("pending", 0, 0)
				for attempt := 0; attempt <= 5; attempt++ {
					decision := fmt.Sprintf(`{"status":"rejected","correction_attempts":%d,"field_issues":[{"field":%q,"message":"Replace this value in round %d"}]}`, attempt, fixture.field, attempt)
					if attempt == 5 && fixture.approveLast {
						decision = `{"status":"approved","correction_attempts":5}`
					}
					var posting models.JobPostingModel
					const attachmentKey = "signup-test/posting.pdf"
					if attempt == 5 && fixture.role == enums.RoleIndividualEmployer {
						document(attachmentKey)
						posting = models.JobPostingModel{
							EmployerID: fixture.id, Title: "Posting from prior approval",
							Attachments: []entities.JobPostingAttachment{{Key: attachmentKey}},
						}
						if err := tx.Create(&posting).Error; err != nil {
							t.Fatal(err)
						}
						wallet := models.EmployerWalletModel{EmployerID: fixture.id, BalanceToman: 100}
						if err := tx.Create(&wallet).Error; err != nil {
							t.Fatal(err)
						}
						if response := callAPI(router, http.MethodPost, adminPath, decision, adminBearer); response.Code != http.StatusConflict {
							t.Fatalf("final rejection with wallet balance: %d %s", response.Code, response.Body)
						}
						assertStatus("pending", 5, 0)
						if err := tx.Model(&wallet).Update("balance_toman", 0).Error; err != nil {
							t.Fatal(err)
						}
					}
					response := callAPI(router, http.MethodPost, adminPath, decision, adminBearer)
					if response.Code != http.StatusOK {
						t.Fatalf("review %d: %d %s", attempt, response.Code, response.Body)
					}
					if attempt == 5 {
						if fixture.approveLast {
							assertStatus("approved", 5, 0)
							if response := submit(4, `{"company_name":"After approval"}`, ""); response.Code != http.StatusConflict {
								t.Fatalf("correction after approval: %d %s", response.Code, response.Body)
							}
							return
						}
						var finalReview struct {
							Status            string                                `json:"status"`
							CorrectionHistory []valueobjects.SignupCorrectionReview `json:"correction_history"`
						}
						if err := json.Unmarshal(response.Body.Bytes(), &finalReview); err != nil || finalReview.Status != "rejected" {
							t.Fatalf("unexpected final review response: %s (%v)", response.Body, err)
						}
						if fixture.role == enums.RoleJobSeeker {
							assertHistory(finalReview.CorrectionHistory, 6)
						}
						assertStatus("rejected", 5, 1)
						if response = callAPI(router, http.MethodGet, signupPath, "", userBearer); response.Code != http.StatusUnauthorized {
							t.Fatalf("deleted account retained access: %d %s", response.Code, response.Body)
						}
						if response = callAPI(router, http.MethodGet, adminDetailPath, "", adminBearer); response.Code != http.StatusNotFound {
							t.Fatalf("deleted account was visible to admin: %d %s", response.Code, response.Body)
						}
						if posting.ID != 0 {
							var stored models.JobPostingModel
							if err := tx.Take(&stored, posting.ID).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
								t.Fatalf("posting remained after employer deletion: %v", err)
							}
							if _, exists := storage.objects[attachmentKey]; exists {
								t.Fatal("posting attachment remained after employer deletion")
							}
						}
						freshCode := ""
						switch fixture.role {
						case enums.RoleParent:
							child, err := factory.JobSeekerRepository().FindByID(ctx, seeker.ID)
							if err != nil || child == nil || child.ParentID != nil {
								t.Fatalf("parent cancellation did not detach the child: %v", err)
							}
							fresh := *parent
							fresh.ID = 0
							if err := factory.ParentRepository().Create(ctx, &fresh); err != nil {
								t.Fatal(err)
							}
							freshCode = fresh.TrackingCode
						case enums.RoleJobSeeker:
							fresh := *seeker
							fresh.ID, fresh.ParentID = 0, nil
							if err := factory.JobSeekerRepository().Create(ctx, &fresh); err != nil {
								t.Fatal(err)
							}
							freshCode = fresh.TrackingCode
						case enums.RoleIndividualEmployer:
							fresh := *individual
							if err := factory.EmployerRepository().CreateIndividual(ctx, &fresh); err != nil {
								t.Fatal(err)
							}
							freshCode = fresh.TrackingCode
						}
						fresh, err := review.Status(ctx, fixture.role, "", freshCode)
						if err != nil || freshCode == fixture.code || fresh.Status != "pending" || fresh.CorrectionsRemaining != 5 {
							t.Fatalf("fresh signup after cancellation: %+v, %v", fresh, err)
						}
						if err := tx.Model(&models.CancelledSignupModel{}).Where("tracking_code = ?", fixture.code).
							Update("status", gorm.Expr("jsonb_set(status, '{status}', to_jsonb(?::text))", "cancelled")).Error; err != nil {
							t.Fatal(err)
						}
						assertStatus("rejected", 5, 1)
						return
					}
					assertStatus("needs_correction", attempt, 1)
					response = callAPI(router, http.MethodGet, signupPath, "", userBearer)
					var form usecase.SignupForm
					if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &form) != nil ||
						form.Data[fixture.field] == nil || len(form.DocumentURLs) == 0 || strings.Contains(response.Body.String(), hash) {
						t.Fatalf("signup form: %d %s", response.Code, response.Body)
					}
					adminDetail := callAPI(router, http.MethodGet, adminDetailPath, "", adminBearer)
					var profile map[string]json.RawMessage
					if err := json.Unmarshal(adminDetail.Body.Bytes(), &profile); err != nil || adminDetail.Code != http.StatusOK {
						t.Fatalf("admin detail: %d %s (%v)", adminDetail.Code, adminDetail.Body, err)
					}
					if fixture.role == enums.RoleIndividualEmployer || fixture.role == enums.RoleLegalEmployer {
						key := "individual"
						if fixture.role == enums.RoleLegalEmployer {
							key = "legal"
						}
						nested := profile[key]
						profile = nil
						if err := json.Unmarshal(nested, &profile); err != nil {
							t.Fatal(err)
						}
					}
					var adminAttempts int
					var adminIssues []valueobjects.SignupFieldIssue
					if json.Unmarshal(profile["correction_attempts"], &adminAttempts) != nil || adminAttempts != attempt ||
						json.Unmarshal(profile["field_issues"], &adminIssues) != nil || len(adminIssues) != 1 || adminIssues[0].Field != fixture.field {
						t.Fatalf("missing admin review metadata: %s", adminDetail.Body)
					}
					assertHistory(form.CorrectionHistory, attempt+1)
					var adminHistory []valueobjects.SignupCorrectionReview
					if err := json.Unmarshal(profile["correction_history"], &adminHistory); err != nil {
						t.Fatalf("missing admin correction history: %s (%v)", adminDetail.Body, err)
					}
					assertHistory(adminHistory, attempt+1)
					fields, files := valueobjects.SignupFields(fixture.role)
					if len(form.Data) != len(fields)+1 || len(form.Data["phone"]) == 0 {
						t.Fatalf("incorrect form fields: %v", form.Data)
					}
					for _, field := range fields {
						if len(form.Data[field]) == 0 {
							t.Fatalf("form missing %s", field)
						}
					}
					for file := range form.DocumentURLs {
						if !slices.Contains(files, file) {
							t.Fatalf("unexpected document key %s", file)
						}
					}
					if attempt > 0 && string(form.Data[fixture.field]) != fmt.Sprintf(`"Corrected %d"`, attempt-1) {
						t.Fatalf("previous correction was not persisted: %s", form.Data[fixture.field])
					}
					if response = submit(attempt, `{"phone":"09123456789"}`, ""); response.Code != http.StatusBadRequest {
						t.Fatalf("accepted an unverified phone change: %d %s", response.Code, response.Body)
					}
					changes := map[string]any{fixture.field: fmt.Sprintf("Corrected %d", attempt)}
					var replacements []string
					if attempt == 0 {
						for _, invalid := range []struct{ data, file string }{
							{"", ""}, {"{}", ""}, {"null", ""}, {"[]", ""}, {"{", ""},
							{fmt.Sprintf(`{%q:%s}`, fixture.field, form.Data[fixture.field]), ""},
							{fmt.Sprintf(`{%q:null}`, fixture.field), ""},
							{`{"identity_document":null}`, ""}, {"", "wrong_role_file"},
						} {
							if response := submit(attempt, invalid.data, invalid.file); response.Code != http.StatusBadRequest {
								t.Fatalf("invalid correction %q %q: %d %s", invalid.data, invalid.file, response.Code, response.Body)
							}
						}
						if fixture.role == enums.RoleLegalEmployer {
							for _, body := range []string{`{"requires_activity_license":true}`, `{"representative_position":"attorney"}`} {
								if response := submit(attempt, body, ""); response.Code != http.StatusBadRequest {
									t.Fatalf("missing conditional document %s: %d %s", body, response.Code, response.Body)
								}
							}
						}
						assertStatus("needs_correction", attempt, 1)
						replacements = []string{"identity_document"}
						switch fixture.role {
						case enums.RoleJobSeeker:
							correctedBirth, err := valueobjects.JalaliFromGregorian(now.AddDate(-19, 0, 0))
							if err != nil {
								t.Fatal(err)
							}
							changes["birth_year"], changes["birth_month"], changes["birth_day"] = correctedBirth.Year, correctedBirth.Month, correctedBirth.Day
							changes["interests"] = []enums.Interest{enums.InterestMarketing, enums.InterestDesign}
						case enums.RoleParent:
							changes["relationship"] = "guardian"
							changes["code"] = "used-invitation"
							changes["consent_accepted"] = true
						case enums.RoleIndividualEmployer:
							changes["website"] = "https://example.com"
							changes["has_legal_guardian"] = true
							replacements = append(replacements, "business_license")
						case enums.RoleLegalEmployer:
							changes["requires_activity_license"] = true
							changes["activities"] = []enums.Interest{enums.InterestMarketing, enums.InterestDesign}
							changes["representative_position"] = "attorney"
							changes["password"] = "NewCorrectionPassword123!"
							replacements = append(replacements, "activity_license", "authorization_document")
						}
					}
					if attempt == 1 && fixture.role == enums.RoleIndividualEmployer {
						if len(form.DocumentURLs["business_license"]) == 0 || string(form.Data["website"]) != `"https://example.com"` {
							t.Fatalf("optional fields were not saved: %s", response.Body)
						}
						changes["business_license"], changes["website"] = nil, nil
					}
					if attempt == 2 && fixture.role == enums.RoleIndividualEmployer {
						if len(form.DocumentURLs["business_license"]) != 0 || string(form.Data["website"]) != "null" {
							t.Fatalf("optional fields were not cleared: %s", response.Body)
						}
					}
					body, err := json.Marshal(changes)
					if err != nil {
						t.Fatal(err)
					}
					editForm := url.Values{"data": {string(body)}}
					if attempt == 0 {
						editForm = url.Values{"phone": {phone}}
						for name, value := range changes {
							if choices, ok := value.([]enums.Interest); ok {
								for _, choice := range choices {
									editForm.Add(name, string(choice))
								}
							} else {
								editForm.Set(name, fmt.Sprint(value))
							}
						}
						if invalid := submitForm(attempt, url.Values{"phone": {"invalid"}, fixture.field: {"Changed"}}); invalid.Code != http.StatusBadRequest {
							t.Fatalf("invalid verified phone accepted: %d %s", invalid.Code, invalid.Body)
						}
					}
					if response = submitForm(attempt, editForm, replacements...); response.Code != http.StatusOK {
						t.Fatalf("resubmit %d: %d %s", attempt, response.Code, response.Body)
					}
					if attempt == 0 {
						if _, exists := storage.objects[fixture.doc]; exists {
							t.Fatal("replaced document is still in storage")
						}
						if fixture.role == enums.RoleParent {
							child, err := factory.JobSeekerRepository().FindByID(ctx, seeker.ID)
							if err != nil || child == nil || child.ParentRelationship != "guardian" {
								t.Fatalf("parent relationship was not updated on the linked child: %v", err)
							}
						}
						if fixture.role == enums.RoleLegalEmployer {
							if r := callAPI(router, http.MethodGet, signupPath, "", userBearer); r.Code != http.StatusUnauthorized {
								t.Fatalf("old token after password change: %d %s", r.Code, r.Body)
							}
							login := callAPI(router, http.MethodPost, "/v1/legal-employers/login", fmt.Sprintf(`{"phone":%q,"password":"NewCorrectionPassword123!"}`, phone), "")
							var access shared.AccessTokenResponse
							if err := json.Unmarshal(login.Body.Bytes(), &access); err != nil || login.Code != http.StatusOK || access.AccessToken == "" {
								t.Fatalf("login after password change: %d %s (%v)", login.Code, login.Body, err)
							}
							userBearer = "Bearer " + access.AccessToken
						}
					}
					if response = submit(attempt, "{}", ""); response.Code != http.StatusConflict {
						t.Fatalf("duplicate submission: %d %s", response.Code, response.Body)
					}
					if response = callAPI(router, http.MethodPost, adminPath, decision, adminBearer); response.Code != http.StatusConflict {
						t.Fatalf("stale admin decision: %d %s", response.Code, response.Body)
					}
					assertStatus("pending", attempt+1, 0)
				}
			})
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
