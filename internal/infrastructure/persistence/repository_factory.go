package persistence

import (
	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/ports"
	domainpostgres "zedlancer/backend/internal/domain/ports/postgres"
	"zedlancer/backend/internal/infrastructure/persistence/repositories/postgres"
)

type RepositoryFactory struct {
	db *gorm.DB
}

func (f *RepositoryFactory) AdminRepository() ports.AdminRepository {
	return postgres.NewAdminRepository(f.db)
}
func (f *RepositoryFactory) AdminReviewRepository() ports.AdminReviewRepository {
	return postgres.NewAdminReviewRepository(f.db)
}

func (f *RepositoryFactory) ParentRepository() ports.ParentRepository {
	return postgres.NewParentRepository(f.db)
}

func (f *RepositoryFactory) JobSeekerRepository() ports.JobSeekerRepository {
	return postgres.NewJobSeekerRepository(f.db)
}

func (f *RepositoryFactory) TokenRevocationRepository() ports.TokenRevocationRepository {
	return postgres.NewTokenRevocationRepository(f.db)
}

func (f *RepositoryFactory) SignupOTPRepository() ports.SignupOTPRepository {
	return postgres.NewSignupOTPRepository(f.db)
}

func (f *RepositoryFactory) LoginAttemptRepository() ports.LoginAttemptRepository {
	return postgres.NewLoginAttemptRepository(f.db)
}

func (f *RepositoryFactory) EmployerRepository() ports.EmployerRepository {
	return postgres.NewEmployerRepository(f.db)
}
func (f *RepositoryFactory) EmployerSignupRepository() ports.EmployerSignupRepository {
	return postgres.NewEmployerSignupRepository(f.db)
}
func (f *RepositoryFactory) EmployerLoginAttemptRepository() ports.LoginAttemptRepository {
	return postgres.NewEmployerLoginAttemptRepository(f.db)
}

func (f *RepositoryFactory) JobPostingRepository() ports.JobPostingRepository {
	return postgres.NewJobPostingRepository(f.db)
}

func (f *RepositoryFactory) JobApplicationRepository() ports.JobApplicationRepository {
	return postgres.NewJobApplicationRepository(f.db)
}

func (f *RepositoryFactory) WorkAgreementRepository() ports.WorkAgreementRepository {
	return postgres.NewWorkAgreementRepository(f.db)
}

func NewRepositoryFactory(db *gorm.DB) *RepositoryFactory {
	return &RepositoryFactory{
		db: db,
	}
}

func (f *RepositoryFactory) UserRepository() domainpostgres.UserRepository {
	return postgres.NewUserRepository(f.db)
}

func (f *RepositoryFactory) LegalEmployerSignupRepository() ports.LegalEmployerSignupRepository {
	return postgres.NewLegalEmployerSignupRepository(f.db)
}

func (f *RepositoryFactory) PasswordResetRepository() ports.PasswordResetRepository {
	return postgres.NewPasswordResetRepository(f.db)
}

func (f *RepositoryFactory) SignupReviewRepository() ports.SignupReviewRepository {
	return postgres.NewAdminReviewRepository(f.db)
}

func (f *RepositoryFactory) AccountDeletionRepository() ports.AccountDeletionRepository {
	return postgres.NewAccountDeletionRepository(f.db)
}

func (f *RepositoryFactory) SkillPassportRepository() ports.SkillPassportRepository {
	return postgres.NewSkillPassportRepository(f.db)
}
