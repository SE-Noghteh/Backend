package persistence_test

import (
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"zedlancer/backend/internal/application/service"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/valueobjects"
	"zedlancer/backend/internal/infrastructure/persistence"
	"zedlancer/backend/internal/infrastructure/persistence/models"
	"zedlancer/backend/internal/infrastructure/security"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/internal/presentation/routes"
	"zedlancer/backend/wire"
)

func TestPostgresParentAndEmployerAccountDeletion(t *testing.T) {
	if os.Getenv("RUN_POSTGRES_INTEGRATION") != "1" {
		t.Skip("set RUN_POSTGRES_INTEGRATION=1")
	}
	if err := godotenv.Load("../../../.env"); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	db := persistence.NewPostgresDatabase()
	for _, fixture := range []struct {
		path string
		role enums.AccountRole
	}{
		{"parents", enums.RoleParent},
		{"individual-employers", enums.RoleIndividualEmployer},
		{"legal-employers", enums.RoleLegalEmployer},
	} {
		t.Run(fixture.path, func(t *testing.T) {
			ctx := t.Context()
			tx := db.Begin()
			if tx.Error != nil {
				t.Fatal(tx.Error)
			}
			defer tx.Rollback()
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			uow := persistence.NewUnitOfWork(tx)
			tokens, err := security.NewJWTManager("account-deletion-integration-secret-at-least-32-bytes", "test", "test", time.Hour)
			check(err)
			hasher, err := security.NewBcryptPasswordHasher()
			check(err)
			const password = "DeletionTest123!"
			hash, err := hasher.Hash(password)
			check(err)
			phone, national, err := fixtureIdentity()
			check(err)
			now := time.Now().UTC()
			document := valueobjects.StoredObject{Key: "identity", ContentType: "image/png", Size: 5}
			storage := &employerTestStorage{objects: map[string][]byte{"identity": []byte("image"), "attachment": []byte("file")}}
			factory := uow.Factory()
			var id uint64
			var posting models.JobPostingModel
			var profile any
			idColumn := "employer_id"
			switch fixture.role {
			case enums.RoleParent:
				parent := &entities.Parent{
					FirstName: "Test", LastName: "Parent", Relationship: "mother", Phone: phone,
					PasswordHash: hash, PhoneVerifiedAt: now, IdentityDocument: &document, ConsentVideo: &document,
				}
				check(factory.ParentRepository().Create(ctx, parent))
				id, profile, idColumn = parent.ID, &models.ParentModel{}, "id"
				child := models.JobSeekerModel{
					Phone: "09121111111", NationalCode: national, Gender: "male", ParentID: &id,
					ParentRelationship: "mother", Interests: []enums.Interest{}, PhoneVerifiedAt: now,
				}
				check(tx.Create(&child).Error)
				check(tx.Create(&models.ParentConnectionRequestModel{JobSeekerID: child.ID, ParentID: id}).Error)
			case enums.RoleIndividualEmployer:
				account := &entities.IndividualEmployer{
					Phone: phone, PasswordHash: hash, NationalCode: national, Gender: enums.GenderMale,
					PhoneVerifiedAt: now, IdentityDocument: document, VerificationVideo: document,
				}
				check(factory.EmployerRepository().CreateIndividual(ctx, account))
				id, profile = account.Employer.ID, &models.IndividualEmployerModel{}
			case enums.RoleLegalEmployer:
				account := &entities.LegalEmployer{
					Phone: phone, PasswordHash: hash, CompanyNationalID: "1" + national,
					LegalEntityType: "limited_liability", RepresentativePosition: "ceo", RepresentativeGender: enums.GenderMale,
					Activities: []enums.Interest{enums.InterestDesign}, EstablishmentDocument: document,
					PhoneVerifiedAt: now, IdentityDocument: document, VerificationVideo: document,
				}
				check(factory.EmployerRepository().CreateLegal(ctx, account))
				id, profile = account.Employer.ID, &models.LegalEmployerModel{}
			}
			if fixture.role != enums.RoleParent {
				posting = models.JobPostingModel{
					EmployerID: id, Title: "Posting", Status: "published",
					Attachments: []entities.JobPostingAttachment{{Key: "attachment"}},
				}
				check(tx.Create(&posting).Error)
				check(tx.Create(&models.EmployerWalletModel{EmployerID: id, BalanceToman: 10}).Error)
				check(tx.Create(&models.JobPostingPublicationModel{JobPostingID: posting.ID, EmployerID: id}).Error)
			}
			router := gin.New()
			deletion := service.NewAccountDeletionService(uow, tokens, hasher, storage)
			routes.SetUpRoutes(router, &wire.Application{
				Controllers: &wire.Controllers{GeneralControllers: &wire.GeneralControllers{
					AccountDeletionController: shared.NewAccountDeletionController(deletion),
				}},
			})
			token, err := tokens.IssueAccessToken(id, fixture.role)
			check(err)
			path := "/v1/" + fixture.path + "/me"
			remove := func(body, bearer string, want int) {
				t.Helper()
				response := callAPI(router, http.MethodDelete, path, body, bearer)
				if response.Code != want {
					t.Fatalf("DELETE returned %d, expected %d: %s", response.Code, want, response.Body)
				}
			}

			bearer := "Bearer " + token.Value
			okBody := `{"password":"` + password + `"}`
			remove(okBody, "", http.StatusUnauthorized)
			remove(`{"password":"DefinitelyWrong123!"}`, bearer, http.StatusUnauthorized)
			if fixture.role != enums.RoleParent {
				remove(okBody, bearer, http.StatusConflict)
				check(tx.Model(&models.EmployerWalletModel{}).Where("employer_id = ?", id).Update("balance_toman", 0).Error)
			}
			remove(okBody, bearer, http.StatusOK)
			remove(okBody, bearer, http.StatusUnauthorized)

			assertCount := func(model any, where string, id uint64, want int64) {
				t.Helper()
				var count int64
				check(tx.Model(model).Where(where, id).Count(&count).Error)
				if count != want {
					t.Fatalf("%T count = %d, want %d", model, count, want)
				}
			}
			assertCount(profile, idColumn+" = ?", id, 0)
			if _, exists := storage.objects["identity"]; exists {
				t.Fatal("identity document was retained")
			}
			if fixture.role == enums.RoleParent {
				assertCount(&models.JobSeekerModel{}, "parent_id = ?", id, 0)
				assertCount(&models.ParentConnectionRequestModel{}, "parent_id = ?", id, 0)
				return
			}
			assertCount(&models.EmployerModel{}, "id = ?", id, 0)
			assertCount(&models.JobPostingModel{}, "id = ?", posting.ID, 0)
			assertCount(&models.JobPostingPublicationModel{}, "job_posting_id = ?", posting.ID, 1)
			if _, exists := storage.objects["attachment"]; exists {
				t.Fatal("posting attachment was retained")
			}
		})
	}
}
