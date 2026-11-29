package httpv1

import (
	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/wire"
)

func SetUpEmployerRoutes(v1 *gin.RouterGroup, app *wire.Application) {
	controllers := app.Controllers.GeneralControllers

	legalEmployers := v1.Group("/legal-employers")
	legalController := controllers.LegalEmployerController
	legalEmployers.GET("/signup-options", legalController.Options)
	legalEmployers.POST("/signup", legalController.Signup)
	legalEmployers.POST("/otp", legalController.RequestOTP)
	legalEmployers.POST("/verify-otp", legalController.VerifyOTP)
	legalEmployers.POST("/login", legalController.Login)
	legalEmployers.POST("/logout", legalController.Logout)
	legalEmployers.GET("/me", legalController.Me)
	legalEmployers.GET("/documents/:kind", legalController.DocumentURL)
	setUpPasswordResetRoutes(legalEmployers, controllers.PasswordResetController, enums.RoleLegalEmployer)

	individualEmployers := v1.Group("/individual-employers")
	individualController := controllers.IndividualEmployerController
	individualEmployers.GET("/signup-options", individualController.Options)
	individualEmployers.POST("/otp", individualController.RequestOTP)
	individualEmployers.POST("/signup", individualController.Signup)
	individualEmployers.POST("/verify-otp", individualController.VerifyOTP)
	individualEmployers.POST("/login", individualController.Login)
	individualEmployers.POST("/logout", individualController.Logout)
	individualEmployers.GET("/me", individualController.Me)
	individualEmployers.GET("/documents/:kind", individualController.DocumentURL)
	setUpPasswordResetRoutes(individualEmployers, controllers.PasswordResetController, enums.RoleIndividualEmployer)

	postingController := controllers.EmployerJobPostingController
	v1.GET("/employer/posting-publication", postingController.QuotePublication)
	workPostings := v1.Group("/employer/job-postings")
	workPostings.POST("", postingController.CreateWork)
	workPostings.GET("/:id", postingController.GetWork)
	workPostings.PUT("/:id", postingController.UpdateWork)
	workPostings.PUT("/:id/attachments", postingController.ReplaceAttachments)
	workPostings.DELETE("/:id", postingController.DeleteWork)

	internshipPostings := v1.Group("/employer/internship-postings")
	internshipPostings.POST("", postingController.CreateInternship)
	internshipPostings.GET("/:id", postingController.GetInternship)
	internshipPostings.PUT("/:id", postingController.UpdateInternship)
	internshipPostings.DELETE("/:id", postingController.DeleteInternship)
}
