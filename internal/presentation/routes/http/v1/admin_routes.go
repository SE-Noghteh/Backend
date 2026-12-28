package httpv1

import (
	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/internal/presentation/middleware"
	"zedlancer/backend/wire"
)

func SetUpAdminRoutes(v1 *gin.RouterGroup, app *wire.Application) {
	controller := app.Controllers.GeneralControllers.AdminController
	admin := v1.Group("/admin")
	admin.POST("/login", controller.Login)
	auth := middleware.NewAdminAuth(app.AdminService)
	admin.Use(auth.Require)
	setUpFinanceAdminRoutes(admin, app.Controllers.GeneralControllers.FinanceController)
	admin.GET("/signup-correction-fields", controller.SignupCorrectionFields)
	admin.GET("/job-seekers", controller.JobSeekers)
	admin.GET("/job-seekers/:id", controller.JobSeeker)
	admin.GET("/job-seekers/:id/documents/video", controller.JobSeekerVideo)
	admin.GET("/job-seekers/:id/documents/identity", controller.JobSeekerIdentityDocument)
	admin.POST("/job-seekers/:id/review", controller.ReviewJobSeeker)
	admin.GET("/parents", controller.Parents)
	admin.GET("/parents/:id", controller.Parent)
	admin.GET("/parents/:id/documents/:kind", controller.ParentDocument)
	admin.POST("/parents/:id/review", controller.ReviewParent)
	admin.GET("/employers", controller.Employers)
	admin.GET("/employers/:id", controller.Employer)
	admin.GET("/employers/:id/documents/:kind", controller.EmployerDocument)
	admin.POST("/employers/:id/review", controller.ReviewEmployer)

	agreements := app.Controllers.GeneralControllers.WorkAgreementController
	work := admin.Group("/work-agreements", shared.WorkAgreementRole(enums.RoleAdmin))
	work.GET("/:id", agreements.AdminWorkDetail)

	collaborations := admin.Group("/work-collaborations", shared.WorkAgreementRole(enums.RoleAdmin))
	collaborations.GET("/:id", agreements.AdminWorkCollaborationDetail)
	collaborations.GET("/:id/versions/:version/submissions/:attempt/attachments/:attachmentId", agreements.AdminWorkAttachment)
	collaborations.GET("/:id/ratings", agreements.AdminWorkRatings)

	admin.GET("/contracts", agreements.AdminList)
	admin.PUT("/disputes/:id/decision", agreements.DecideDispute)
	admin.POST("/contracts/:id/settlement", agreements.RecordSettlement)
}
