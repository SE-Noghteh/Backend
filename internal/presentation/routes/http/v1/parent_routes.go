package httpv1

import (
	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/wire"
)

func SetUpParentRoutes(v1 *gin.RouterGroup, app *wire.Application) {
	controllers := app.Controllers.GeneralControllers
	parents := v1.Group("/parents")
	parentController := controllers.ParentController
	parents.POST("/invitations/validate", parentController.ValidateInvitation)
	parents.POST("/signup", parentController.Signup)
	setUpSignupReviewRoutes(parents, controllers.SignupReviewController, enums.RoleParent, controllers.SignupReviewController.ResubmitParent())
	parents.POST("/otp", parentController.ResendOTP)
	parents.POST("/verify-otp", parentController.VerifyOTP)

	account := controllers.ParentAccountController
	parents.POST("/login", account.Login)
	parents.POST("/logout", account.Logout)
	parents.GET("/me", account.Me)
	parents.DELETE("/me", controllers.AccountDeletionController.DeleteParent)
	parents.GET("/children", account.Children)
	parents.GET("/connection-requests", account.ConnectionRequests)
	parents.POST("/connection-requests/:job_seeker_id/decision", account.DecideConnection)
	setUpPasswordResetRoutes(parents, controllers.PasswordResetController, enums.RoleParent)

	agreements := controllers.WorkAgreementController
	work := parents.Group("/work-agreements", shared.WorkAgreementRole(enums.RoleParent))
	work.GET("/:id", agreements.ParentWorkDetail)
	work.PUT("/:id/parent-decision", agreements.DecideWorkParent)

	parents.GET("/contract-approvals", agreements.ParentList)
	parents.PUT("/contract-approvals/:id/decision", agreements.ParentDecision)
}
