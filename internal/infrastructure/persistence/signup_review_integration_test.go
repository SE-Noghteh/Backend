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
	"os"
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
		routes.SetUpRoutes(router, &wire.Application{
			AdminService: admin,
			Controllers: &wire.Controllers{GeneralControllers: &wire.GeneralControllers{
				AdminController: adminapi.NewAdminController(admin), SignupReviewController: shared.NewSignupReviewController(review),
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
				adminPath := fmt.Sprintf("/v1/admin/%s/%d/review", fixture.adminPath, fixture.id)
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
				submit := func(attempt int, data string, replaceDocument bool) *httptest.ResponseRecorder {
					t.Helper()
					var body bytes.Buffer
					writer := multipart.NewWriter(&body)
					if err := writer.WriteField("correction_attempts", fmt.Sprint(attempt)); err != nil {
						t.Fatal(err)
					}
					if err := writer.WriteField("data", data); err != nil {
						t.Fatal(err)
					}
					if replaceDocument {
						file, err := writer.CreateFormFile("identity_document", "replacement.png")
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
				assertStatus := func(want string, attempts int, issues int) {
					t.Helper()
					status := readStatus()
					if status.Status != want || status.CorrectionAttempts != attempts || status.CorrectionsRemaining != 5-attempts || len(status.FieldIssues) != issues {
						t.Fatalf("unexpected status: %+v", status)
					}
				}
				assertStatus("pending", 0, 0)
				for attempt := 0; attempt <= 5; attempt++ {
					decision := fmt.Sprintf(`{"approved":false,"correction_attempts":%d,"field_issues":[{"field":%q,"message":"Replace this value"}]}`, attempt, fixture.field)
					if attempt == 5 && fixture.approveLast {
						decision = `{"approved":true,"correction_attempts":5}`
					}
					response := callAPI(router, http.MethodPost, adminPath, decision, adminBearer)
					if response.Code != http.StatusOK {
						t.Fatalf("review %d: %d %s", attempt, response.Code, response.Body)
					}
					if attempt == 5 {
						if fixture.approveLast {
							assertStatus("approved", 5, 0)
							return
						}
						assertStatus("cancelled", 5, 1)
						if response = callAPI(router, http.MethodGet, signupPath, "", userBearer); response.Code != http.StatusUnauthorized {
							t.Fatalf("deleted account retained access: %d %s", response.Code, response.Body)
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
						assertStatus("cancelled", 5, 1)
						return
					}
					assertStatus("needs_correction", attempt, 1)
					response = callAPI(router, http.MethodGet, signupPath, "", userBearer)
					var form usecase.SignupForm
					if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &form) != nil ||
						form.Data[fixture.field] == nil || len(form.DocumentURLs) == 0 || strings.Contains(response.Body.String(), hash) {
						t.Fatalf("signup form: %d %s", response.Code, response.Body)
					}
					if attempt > 0 && string(form.Data[fixture.field]) != fmt.Sprintf(`"Corrected %d"`, attempt-1) {
						t.Fatalf("previous correction was not persisted: %s", form.Data[fixture.field])
					}
					if response = submit(attempt, `{"phone":"09123456789"}`, false); response.Code != http.StatusBadRequest {
						t.Fatalf("accepted an unverified phone change: %d %s", response.Code, response.Body)
					}
					if response = submit(attempt, fmt.Sprintf(`{%q:"Corrected %d"}`, fixture.field, attempt), attempt == 0); response.Code != http.StatusOK {
						t.Fatalf("resubmit %d: %d %s", attempt, response.Code, response.Body)
					}
					if attempt == 0 {
						if _, exists := storage.objects[fixture.doc]; exists {
							t.Fatal("replaced document is still in storage")
						}
					}
					if response = submit(attempt, "{}", false); response.Code != http.StatusConflict {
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
