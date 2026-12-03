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

	opportunityController := app.Controllers.GeneralControllers.OpportunityController
	v1.GET("/opportunities", opportunityController.ListOpportunities)
	v1.GET("/opportunities/:id", opportunityController.GetOpportunity)

	agreements := app.Controllers.GeneralControllers.WorkAgreementController
	v1.GET("/contracts/:id", agreements.Read)
	v1.POST("/payments/callback/gateway", agreements.Callback)
}
