package httpv1

import (
	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/presentation/controllers/v1/general"
	"zedlancer/backend/wire"
)

func SetUpGeneralRoutes(v1 *gin.RouterGroup, app *wire.Application) {
	v1.GET("/provinces", general.ListProvinces)
	v1.GET("/cities", general.ListCities)
	v1.GET("/skills", general.ListSkills)
	v1.GET("/categories", general.ListCategories)

	opportunityController := app.Controllers.GeneralControllers.OpportunityController
	v1.GET("/opportunities", opportunityController.ListOpportunities)
	v1.GET("/opportunities/:id", opportunityController.GetOpportunity)

	agreements := app.Controllers.GeneralControllers.WorkAgreementController
	v1.GET("/contracts/:id", agreements.Read)

	work := v1.Group("/work-agreements/:id")
	work.PUT("/terms", agreements.SubmitWorkTerms)
	work.PUT("/terms/approval", agreements.ApproveWorkTerms)
	work.PUT("/terms/cancellation", agreements.CancelWorkTerms)
	work.PUT("/delivery-plan", agreements.SubmitWorkPlan)
	work.PUT("/delivery-plan/review", agreements.ReviewWorkPlan)
	work.PUT("/final-approval", agreements.ApproveWorkFinal)
	work.PUT("/parent-decision", agreements.DecideWorkParent)
	work.POST("/wallet/top-up", agreements.TopUpWorkWallet)
	submissions := work.Group("/versions/:version/submissions/:attempt")
	submissions.PUT("", agreements.SubmitWorkVersion)
	submissions.PUT("/review", agreements.ReviewWorkVersion)
	submissions.GET("/attachments/:attachmentId", agreements.WorkAttachmentURL)
	work.POST("/ratings", agreements.RateWork)
	work.GET("/ratings", agreements.WorkRatings)

	// These workflow routes serve internships. Work uses its dedicated routes above.
	v1.POST("/contracts/:id/change-requests", agreements.ProposeChange)
	v1.GET("/contracts/:id/change-requests", agreements.ChangeRequests)
	v1.PUT("/contracts/:id/change-requests/:requestId/decision", agreements.DecideChange)
	v1.GET("/contracts/:id/versions", agreements.Versions)
	v1.GET("/contracts/:id/deliveries", agreements.Deliveries)
	v1.GET("/contracts/:id/deliveries/:deliveryId/attachments/:attachmentId", agreements.AttachmentURL)
	v1.POST("/contracts/:id/reports", agreements.ReportProblem)
	v1.GET("/contracts/:id/reports", agreements.Reports)
	v1.POST("/contracts/:id/disputes", agreements.OpenDispute)
	v1.GET("/contracts/:id/disputes", agreements.Disputes)
	v1.GET("/contracts/:id/settlement", agreements.Settlement)
	v1.POST("/contracts/:id/ratings", agreements.RateAgreement)
	v1.GET("/contracts/:id/ratings", agreements.Ratings)
	v1.GET("/contracts/:id/payment-schedule", agreements.PaymentSchedule)
	v1.POST("/payments/callback/gateway", agreements.Callback)
}
