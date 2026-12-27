package httpv1

import (
	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/wire"
)

func SetUpEmployerRoutes(v1 *gin.RouterGroup, app *wire.Application) {
	controllers := app.Controllers.GeneralControllers

	legalEmployers := v1.Group("/legal-employers")
	legalController := controllers.LegalEmployerController
	legalEmployers.GET("/signup-options", legalController.Options)
	legalEmployers.POST("/signup", legalController.Signup)
	setUpSignupReviewRoutes(legalEmployers, controllers.SignupReviewController, enums.RoleLegalEmployer, controllers.SignupReviewController.ResubmitLegalEmployer())
	legalEmployers.POST("/otp", legalController.RequestOTP)
	legalEmployers.POST("/verify-otp", legalController.VerifyOTP)
	legalEmployers.POST("/login", legalController.Login)
	legalEmployers.POST("/logout", legalController.Logout)
	legalEmployers.GET("/me", legalController.Me)
	legalEmployers.DELETE("/me", controllers.AccountDeletionController.DeleteLegalEmployer)
	legalEmployers.GET("/documents/:kind", legalController.DocumentURL)
	setUpPasswordResetRoutes(legalEmployers, controllers.PasswordResetController, enums.RoleLegalEmployer)

	individualEmployers := v1.Group("/individual-employers")
	individualController := controllers.IndividualEmployerController
	individualEmployers.GET("/signup-options", individualController.Options)
	individualEmployers.POST("/otp", individualController.RequestOTP)
	individualEmployers.POST("/signup", individualController.Signup)
	setUpSignupReviewRoutes(individualEmployers, controllers.SignupReviewController, enums.RoleIndividualEmployer, controllers.SignupReviewController.ResubmitIndividualEmployer())
	individualEmployers.POST("/verify-otp", individualController.VerifyOTP)
	individualEmployers.POST("/login", individualController.Login)
	individualEmployers.POST("/logout", individualController.Logout)
	individualEmployers.GET("/me", individualController.Me)
	individualEmployers.DELETE("/me", controllers.AccountDeletionController.DeleteIndividualEmployer)
	individualEmployers.GET("/documents/:kind", individualController.DocumentURL)
	setUpPasswordResetRoutes(individualEmployers, controllers.PasswordResetController, enums.RoleIndividualEmployer)

	v1.GET("/employer/applications", controllers.JobApplicationController.ListOwned)
	v1.GET("/employer/applications/:id", controllers.JobApplicationController.GetEmployerApplication)
	v1.GET("/employer/applications/:id/resume", controllers.JobApplicationController.GetEmployerApplicantResume)
	v1.GET("/employer/applications/:id/portfolio", controllers.JobApplicationController.GetEmployerApplicantPortfolio)
	v1.PUT("/employer/applications/:id/decision", controllers.JobApplicationController.Decide)

	postingController := controllers.EmployerJobPostingController
	v1.GET("/employer/posting-publication", postingController.QuotePublication)
	v1.POST("/employer/wallet/top-up", postingController.TopUpWalletForPublication)
	v1.GET("/employer/postings", postingController.ListOwnedPostings)
	workPostings := v1.Group("/employer/job-postings")
	workPostings.POST("/drafts", postingController.CreateWorkDraft)
	workPostings.POST("/:id/publish", postingController.PublishWorkDraft)
	workPostings.GET("/:id", postingController.GetWork)
	workPostings.PUT("/:id", postingController.UpdateWork)
	workPostings.PUT("/:id/attachments", postingController.ReplaceAttachments)
	workPostings.DELETE("/:id", postingController.DeleteWork)

	internshipPostings := v1.Group("/employer/internship-postings")
	internshipPostings.POST("", postingController.CreateInternship)
	internshipPostings.POST("/preview", postingController.PreviewInternship)
	internshipPostings.GET("/:id", postingController.GetInternship)
	internshipPostings.PUT("/:id", postingController.UpdateInternship)
	internshipPostings.DELETE("/:id", postingController.DeleteInternship)

	agreements := controllers.WorkAgreementController
	internshipPostings.GET("/:id/enrollments", agreements.EmployerInternshipEnrollments)
	internshipPostings.GET("/:id/learning", agreements.EmployerInternshipLearning)
	internshipPostings.PUT("/:id/learning", agreements.SaveInternshipLearning)
	internshipPostings.POST("/:id/learning/lessons/:lessonId/resources", agreements.UploadInternshipResource)
	internshipPostings.GET("/:id/learning/resources/:resourceId", agreements.EmployerInternshipResource)
	internshipPostings.DELETE("/:id/learning/resources/:resourceId", agreements.DeleteInternshipResource)
	work := v1.Group("/employer/work-agreements", shared.WorkAgreementRole(enums.RoleIndividualEmployer))
	work.GET("", agreements.EmployerWorkList)
	work.GET("/:id", agreements.EmployerWorkDetail)
	work.GET("/:id/chat/messages", agreements.EmployerWorkChatHistory)
	work.GET("/:id/chat/ws", agreements.EmployerWorkChatSocket)
	work.PUT("/:id/terms", agreements.SubmitWorkTerms)
	work.PUT("/:id/terms/cancellation", agreements.CancelWorkTerms)
	work.PUT("/:id/delivery-plan", agreements.SubmitWorkPlan)
	work.PUT("/:id/final-approval", agreements.EmployerWorkFinal)

	collaborations := v1.Group("/employer/work-collaborations", shared.WorkAgreementRole(enums.RoleIndividualEmployer))
	collaborations.GET("", agreements.EmployerWorkCollaborationList)
	collaborations.GET("/:id", agreements.EmployerWorkCollaborationDetail)
	collaborations.POST("/:id/wallet/top-up", agreements.TopUpWorkWallet)
	collaborations.GET("/:id/versions/:version/submissions/:attempt/attachments/:attachmentId", agreements.EmployerWorkAttachment)
	collaborations.PUT("/:id/versions/:version/submissions/:attempt/review", agreements.ReviewWorkVersion)
	collaborations.POST("/:id/ratings", agreements.EmployerWorkRate)
	collaborations.GET("/:id/ratings", agreements.EmployerWorkRatings)

	contracts := v1.Group("/employer/contracts")
	contracts.GET("", agreements.EmployerList)
	contracts.PUT("/:id/cancellation", agreements.Cancel)
	contracts.POST("/:id/payments", agreements.Pay)
	contracts.POST("/:id/delivery-receipts", agreements.RecordReceipt)
	contracts.PUT("/:id/deliveries/:deliveryId/decision", agreements.DecideDelivery)
	contracts.POST("/:id/installments/:installmentId/payments", agreements.PayInstallment)
	contracts.POST("/:id/change-requests/:requestId/payments", agreements.PayChange)
}
