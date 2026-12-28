//go:build wireinject
// +build wireinject

package wire

import (
	"zedlancer/backend/bootstrap"
	"zedlancer/backend/internal/application/service"
	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/infrastructure/media"
	"zedlancer/backend/internal/infrastructure/payment"
	"zedlancer/backend/internal/infrastructure/persistence"
	"zedlancer/backend/internal/infrastructure/persistence/repositories/postgres"
	"zedlancer/backend/internal/infrastructure/security"
	"zedlancer/backend/internal/infrastructure/sms"
	"zedlancer/backend/internal/infrastructure/storage"
	"zedlancer/backend/internal/presentation/controllers/v1/admin"
	"zedlancer/backend/internal/presentation/controllers/v1/employer"
	"zedlancer/backend/internal/presentation/controllers/v1/general"
	"zedlancer/backend/internal/presentation/controllers/v1/job_seeker"
	"zedlancer/backend/internal/presentation/controllers/v1/parent"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"

	"github.com/google/wire"
)

var RepositoryProviderSet = wire.NewSet(
	persistence.NewRepositoryFactory,
	postgres.NewSkillPassportRepository,
	postgres.NewTicketRepository,
	postgres.NewFinanceRepository,
	wire.Bind(new(ports.FinanceRepository), new(*postgres.FinanceRepository)),
	wire.Bind(new(ports.TicketRepository), new(*postgres.TicketRepository)),
	wire.Bind(new(ports.SkillPassportRepository), new(*postgres.SkillPassportRepository)),
	persistence.NewUnitOfWork,
	persistence.NewPostgresDatabase,
	wire.Bind(new(ports.RepositoryFactory), new(*persistence.RepositoryFactory)),
	wire.Bind(new(ports.UnitOfWork), new(*persistence.UnitOfWork)),
)
var ServiceProviderSet = wire.NewSet(
	service.NewAdminService,
	service.NewSignupReviewService,
	service.NewAccountDeletionService,
	wire.Bind(new(usecase.AccountDeletionService), new(*service.AccountDeletionService)),
	wire.Bind(new(usecase.SignupReviewService), new(*service.SignupReviewService)),
	wire.Bind(new(usecase.AdminService), new(*service.AdminService)),
	wire.Bind(new(ports.AdminTokenManager), new(*security.JWTManager)),
	service.NewParentService,
	wire.Bind(new(ports.ParentInvitationCodeCipher), new(*security.JWTManager)),
	service.NewParentAccountService,
	service.NewPasswordResetService,
	wire.Bind(new(usecase.PasswordResetService), new(*service.PasswordResetService)),
	wire.Bind(new(ports.PasswordResetSender), new(*sms.FerzzSender)),
	wire.Bind(new(ports.EmployerTokenManager), new(*security.JWTManager)),
	wire.Bind(new(usecase.ParentAccountService), new(*service.ParentAccountService)),
	wire.Bind(new(ports.ParentTokenManager), new(*security.JWTManager)),
	wire.Bind(new(usecase.ParentService), new(*service.ParentService)),
	storage.NewS3Storage,
	media.NewValidator,
	service.NewIndividualEmployerService,
	service.NewLegalEmployerService,
	wire.Bind(new(usecase.LegalEmployerService), new(*service.LegalEmployerService)),
	wire.Bind(new(ports.Storage), new(*storage.S3Storage)),
	wire.Bind(new(ports.MediaValidator), new(*media.Validator)),
	wire.Bind(new(usecase.IndividualEmployerService), new(*service.IndividualEmployerService)),
	security.NewBcryptPasswordHasher,
	security.ProvideJWTManager,
	service.NewJobSeekerAuthService,
	wire.Bind(new(ports.PasswordHasher), new(*security.BcryptPasswordHasher)),
	wire.Bind(new(ports.TokenManager), new(*security.JWTManager)),
	wire.Bind(new(ports.JobSeekerTokenManager), new(*security.JWTManager)),
	wire.Bind(new(usecase.JobSeekerAuthService), new(*service.JobSeekerAuthService)),
	service.NewJobSeekerService,
	sms.NewFerzzSender,
	wire.Bind(new(ports.OTPSender), new(*sms.FerzzSender)),
	wire.Bind(new(usecase.JobSeekerService), new(*service.JobSeekerService)),
	service.NewUserService,
	service.NewEmployerJobPostingService,
	service.NewWorkAgreementService,
	service.NewFinanceService,
	service.NewTicketService,
	service.NewSkillPassportService,
	payment.NewWorkGateway,
	wire.Bind(new(ports.WorkPaymentGateway), new(*payment.WorkGateway)),
	wire.Bind(new(usecase.WorkAgreementService), new(*service.WorkAgreementService)),
	wire.Bind(new(usecase.JobApplicationService), new(*service.EmployerJobPostingService)),
	wire.Bind(new(ports.JobPostingAttachmentValidator), new(*media.Validator)),
	wire.Bind(new(ports.AgreementMediaValidator), new(*media.Validator)),
	wire.Bind(new(usecase.UserService), new(*service.UserService)),
	wire.Bind(new(usecase.EmployerJobPostingService), new(*service.EmployerJobPostingService)),
)

var GeneralControllersProviderSet = wire.NewSet(
	admin.NewAdminController,
	parent.NewParentController,
	parent.NewParentAccountController,
	shared.NewPasswordResetController,
	shared.NewSignupReviewController,
	shared.NewAccountDeletionController,
	employer.NewIndividualEmployerController,
	employer.NewLegalEmployerController,
	jobseeker.NewJobSeekerAuthController,
	jobseeker.NewSkillPassportController,
	jobseeker.NewJobSeekerController,
	jobseeker.NewParentApprovalController,
	jobseeker.NewJobSeekerOpportunityController,
	general.NewOpportunityController,
	general.NewGeneralUserController,
	employer.NewEmployerJobPostingController,
	shared.NewJobApplicationController,
	shared.NewWorkAgreementController,
	shared.NewFinanceController,
	shared.NewTicketController,
	wire.Struct(new(GeneralControllers), "*"),
)

var ControllersProviderSet = wire.NewSet(
	wire.Struct(new(Controllers), "*"),
)

var ProviderSet = wire.NewSet(
	ControllersProviderSet,
	GeneralControllersProviderSet,
	ServiceProviderSet,
	RepositoryProviderSet,
)

type GeneralControllers struct {
	FinanceController              *shared.FinanceController
	SkillPassportController        *jobseeker.SkillPassportController
	AdminController                *admin.AdminController
	SignupReviewController         *shared.SignupReviewController
	AccountDeletionController      *shared.AccountDeletionController
	ParentController               *parent.ParentController
	ParentAccountController        *parent.ParentAccountController
	PasswordResetController        *shared.PasswordResetController
	LegalEmployerController        *employer.LegalEmployerController
	IndividualEmployerController   *employer.IndividualEmployerController
	JobSeekerAuthController        *jobseeker.JobSeekerAuthController
	JobSeekerController            *jobseeker.JobSeekerController
	GeneralUserController          *general.GeneralUserController
	EmployerJobPostingController   *employer.EmployerJobPostingController
	ParentApprovalController       *jobseeker.ParentApprovalController
	JobSeekerOpportunityController *jobseeker.JobSeekerOpportunityController
	OpportunityController          *general.OpportunityController
	JobApplicationController       *shared.JobApplicationController
	WorkAgreementController        *shared.WorkAgreementController
	TicketController               *shared.TicketController
}

type Controllers struct {
	GeneralControllers *GeneralControllers
}

type Application struct {
	AdminService         usecase.AdminService
	Controllers          *Controllers
	JobSeekerAuthService usecase.JobSeekerAuthService
}

func NewApplication(controllers *Controllers, auth usecase.JobSeekerAuthService, admin usecase.AdminService) *Application {
	return &Application{
		AdminService:         admin,
		Controllers:          controllers,
		JobSeekerAuthService: auth,
	}
}

func InitializeApplication(container *bootstrap.Config) (*Application, error) {
	wire.Build(
		ProviderSet,
		NewApplication,
	)
	return &Application{}, nil
}
