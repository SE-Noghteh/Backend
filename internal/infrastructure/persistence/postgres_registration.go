package persistence

import (
	"fmt"
	"sync"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"zedlancer/backend/bootstrap"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

var dbInstance *gorm.DB
var dbOnce sync.Once

func NewPostgresDatabase() *gorm.DB {
	dbConfig := bootstrap.Run().Env.DB
	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=UTC",
		dbConfig.Host,
		dbConfig.User,
		dbConfig.Password,
		dbConfig.Name,
		dbConfig.Port,
	)

	dbOnce.Do(func() {
		db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
		if err != nil {
			panic(fmt.Errorf("failed to connect database"))
		}

		dbInstance = db

		// seeder := seeder.NewDatabaseSeeder(db)
		// seeder.ClearAll()

		if err := db.AutoMigrate(
			&models.AdminModel{},
			&models.CancelledSignupModel{},
			&models.AdminLoginAttemptModel{},
			&models.JobSeekerModel{},
			&models.SkillPassportPortfolioRow{},
			&models.SignupOTPModel{},
			&models.JobSeekerPhoneChangeOTPModel{},
			&models.PasswordResetModel{},
			&models.ParentModel{},
			&models.ParentInvitationModel{},
			&models.ParentSignupOTPModel{},
			&models.ParentConnectionRequestModel{},
			&models.ParentLoginAttemptModel{},
			&models.LoginAttemptModel{},
			&models.RevokedAccessTokenModel{},
			&models.EmployerModel{},
			&models.IndividualEmployerModel{},
			&models.LegalEmployerModel{},
			&models.EmployerSignupOTPModel{},
			&models.LegalEmployerSignupOTPModel{},
			&models.EmployerLoginAttemptModel{},
			&models.JobPostingModel{},
			&models.InternshipLearningRow{},
			&models.EmployerWalletModel{},
			&models.FinanceTopUpRow{},
			&models.FinanceDestinationRow{},
			&models.FinanceWithdrawalRow{},
			&models.FinanceLedgerRow{},
			&models.JobPostingPublicationModel{},
			&models.SavedJobPostingModel{},
			&models.JobApplicationModel{},
			&models.WorkAgreementModel{},
			&models.InternshipCertificateRow{},
			&models.WorkPaymentModel{},
			&models.WorkCollaborationRow{},
			&models.WorkChatMessageRow{},
			&models.TicketRow{},
			&models.TicketMessageRow{},
			&models.JobSeekerWalletModel{},
			&models.AgreementWorkflowRow{},
			&models.AgreementInstallmentRow{},
			&models.AgreementDisputeIndex{},
			&models.AgreementTransferRow{},
		); err != nil {
			panic(err)
		}
		// The replacement work-only index is installed by AutoMigrate before removing the old index.
		if err := db.Exec("DROP INDEX IF EXISTS one_active_work_agreement").Error; err != nil {
			panic(err)
		}
		// Replace the original work-only constraint after the replacement constraint is installed.
		if db.Migrator().HasConstraint(&models.WorkAgreementModel{}, "agreement_positive_amount") {
			if err := db.Migrator().DropConstraint(&models.WorkAgreementModel{}, "agreement_positive_amount"); err != nil {
				panic(err)
			}
		}

		// Parent connection is the flow state; remove the obsolete stage column.
		if err := db.Exec("ALTER TABLE job_seekers DROP COLUMN IF EXISTS signup_status").Error; err != nil {
			panic(err)
		}
		// Existing databases still have the ten-city allowlist. Signup validates against the shared catalog.
		if err := db.Exec("ALTER TABLE job_seekers DROP CONSTRAINT IF EXISTS job_seekers_city").Error; err != nil {
			panic(err)
		}
		if err := migrateLegacyEmployerTerms(db); err != nil {
			panic(err)
		}
		if err := migrateSignupCorrectionHistory(db); err != nil {
			panic(err)
		}
		if err := migrateWorkNegotiations(db); err != nil {
			panic(err)
		}

		// if err := seeder.SeedAll(); err != nil {
		// 	panic(fmt.Errorf("failed to seed database, error: %s", err.Error()))
		// }

	})

	return dbInstance
}
