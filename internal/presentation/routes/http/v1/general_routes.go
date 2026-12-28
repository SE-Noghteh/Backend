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
	v1.GET("/contracts/:id/internship-certificate", agreements.InternshipCertificate)
	v1.GET("/contracts/:id/internship-agreement", agreements.DownloadInternshipAgreement)
	v1.GET("/internship-certificates/:code", agreements.VerifyInternshipCertificate)
	v1.PUT("/contracts/:id/internship-signature", agreements.SignInternship)
	v1.POST("/contracts/:id/internship-activities", agreements.RecordInternshipActivity)
	v1.POST("/contracts/:id/internship-deadlines", agreements.RequestInternshipDeadline)
	v1.PUT("/contracts/:id/internship-deadlines/:requestId/decision", agreements.DecideInternshipDeadline)
	v1.PUT("/contracts/:id/internship-partial-completion", agreements.CloseInternshipPartially)
	v1.POST("/contracts/:id/internship-comments", agreements.CommentInternship)
	v1.PUT("/contracts/:id/internship-revision", agreements.ReviseInternship)
	v1.PUT("/contracts/:id/internship-withdrawal", agreements.WithdrawInternship)

	// These workflow routes serve internships.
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
	finance := app.Controllers.GeneralControllers.FinanceController
	if finance != nil {
		v1.POST("/payments/callback/gateway", finance.GatewayCallback)
	} else {
		v1.POST("/payments/callback/gateway", agreements.Callback)
	}
}
