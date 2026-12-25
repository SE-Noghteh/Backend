package persistence

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/joho/godotenv"
	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func TestPostgresWorkCollaborationMigration(t *testing.T) {
	if os.Getenv("RUN_POSTGRES_INTEGRATION") != "1" {
		t.Skip("set RUN_POSTGRES_INTEGRATION=1")
	}
	if err := godotenv.Load("../../../.env"); err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("rollback work migration fixtures")
	err := NewPostgresDatabase().Transaction(func(tx *gorm.DB) error {
		employer := models.EmployerModel{Type: enums.EmployerIndividual}
		if err := tx.Create(&employer).Error; err != nil {
			return err
		}
		now := time.Now()
		seeker := models.JobSeekerModel{
			FirstName: "Migration", LastName: "Test", BirthDate: "1380/01/01", Gender: "male", City: "تهران",
			Phone: fmt.Sprintf("09%09d", now.UnixNano()%1_000_000_000), NationalCode: fmt.Sprintf("%010d", now.UnixNano()%10_000_000_000),
			PhoneVerifiedAt: now, Interests: []enums.Interest{enums.InterestDesign},
		}
		if err := tx.Create(&seeker).Error; err != nil {
			return err
		}
		for _, test := range []struct {
			name         string
			kind         entities.JobPostingType
			status       entities.WorkAgreementStatus
			heldToman    int64
			payment      entities.WorkPaymentStatus
			hasDelivery  bool
			wantMigrated bool
		}{
			{name: "unfunded draft", kind: entities.WorkPosting, status: entities.AwaitingSeekerApproval, wantMigrated: true},
			{name: "failed checkout", kind: entities.WorkPosting, status: entities.AwaitingEmployerPayment, payment: entities.PaymentFailed, wantMigrated: true},
			{name: "pending checkout", kind: entities.WorkPosting, status: entities.AwaitingEmployerPayment, payment: entities.PaymentPending},
			{name: "held funds", kind: entities.WorkPosting, status: entities.AgreementInProgress, heldToman: 10, payment: entities.PaymentHeld},
			{name: "delivery history", kind: entities.WorkPosting, status: entities.AwaitingEmployerPayment, hasDelivery: true},
			{name: "internship", kind: entities.InternshipPosting, status: entities.AwaitingSeekerApproval},
		} {
			t.Run(test.name, func(t *testing.T) {
				terms := []byte(fmt.Sprintf(`{"opportunity_type":%q}`, test.kind))
				posting := models.JobPostingModel{Title: test.name, EmployerID: employer.ID, Details: terms, Status: "published"}
				if err := tx.Create(&posting).Error; err != nil {
					t.Fatal(err)
				}
				application := models.JobApplicationModel{JobPostingID: posting.ID, JobSeekerID: seeker.ID, Status: entities.JobApplicationNegotiating}
				if err := tx.Create(&application).Error; err != nil {
					t.Fatal(err)
				}
				agreement := models.WorkAgreementRow{
					JobApplicationID: application.ID, JobPostingID: posting.ID, EmployerID: employer.ID, JobSeekerID: seeker.ID,
					Title: posting.Title, OpportunityType: test.kind, Terms: terms, Status: test.status,
					Active: true, AmountToman: 10, HeldAmountToman: test.heldToman, StartsAt: now.Add(time.Hour),
				}
				if err := tx.Create(&agreement).Error; err != nil {
					t.Fatal(err)
				}
				if test.payment != "" {
					payment := models.WorkPaymentRow{
						ID: fmt.Sprintf("migration-test-%d", agreement.ID), WorkAgreementID: agreement.ID, IdempotencyKey: "migration-test",
						AmountToman: agreement.AmountToman, Status: test.payment,
					}
					if err := tx.Create(&payment).Error; err != nil {
						t.Fatal(err)
					}
				}
				legacy := models.AgreementWorkflowRow{ContractID: agreement.ID, State: entities.AgreementWorkflow{
					Versions: []entities.AgreementVersion{{ID: 1, CreatedAt: now}},
				}}
				if test.hasDelivery {
					legacy.State.Deliveries = []entities.AgreementDelivery{{ID: 1, CreatedAt: now}}
				}
				if err := tx.Create(&legacy).Error; err != nil {
					t.Fatal(err)
				}
				for range 2 {
					if err := migrateWorkNegotiations(tx); err != nil {
						t.Fatal(err)
					}
				}
				var migrated models.WorkAgreementRow
				if err := tx.Take(&migrated, agreement.ID).Error; err != nil {
					t.Fatal(err)
				}
				var count int64
				if err := tx.Model(&models.WorkCollaborationRow{}).Where("contract_id = ?", agreement.ID).Count(&count).Error; err != nil {
					t.Fatal(err)
				}
				if test.wantMigrated {
					if !migrated.VersionedWork || migrated.Status != entities.AwaitingWorkTerms || count != 1 || migrated.AmountToman != 0 {
						t.Fatalf("migration did not restart negotiation: %+v, flow count %d", migrated, count)
					}
				} else if migrated.VersionedWork || migrated.Status != test.status || migrated.HeldAmountToman != test.heldToman || count != 0 {
					t.Fatalf("migration changed existing agreement: %+v, flow count %d", migrated, count)
				}
				if err := tx.Take(&legacy, "contract_id = ?", agreement.ID).Error; err != nil || len(legacy.State.Versions) != 1 {
					t.Fatalf("legacy workflow history missing: %+v (%v)", legacy, err)
				}
			})
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
