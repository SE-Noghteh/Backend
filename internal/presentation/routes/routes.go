package routes

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/middleware"
	httpv1 "zedlancer/backend/internal/presentation/routes/http/v1"
	"zedlancer/backend/internal/presentation/swagger"
	"zedlancer/backend/wire"
)

func SetUpRoutes(ginEngine *gin.Engine, app *wire.Application) {
	ginEngine.Use(
		middleware.NewCORSMiddleware().CORS(),
		middleware.NewLocalizationMiddleware().AddTranslator,
		middleware.RecoveryMiddleware(),
	)
	ginEngine.NoRoute(func(ctx *gin.Context) {
		controllers.RespondErrorMessage(ctx, http.StatusNotFound, "errors.routeNotFound")
	})
	ginEngine.GET("/swagger", func(ctx *gin.Context) {
		ctx.Redirect(302, "/swagger/index.html")
	})
	ginEngine.GET("/swagger/*any", swagger.Handler())
	v1 := ginEngine.Group("/v1")
	httpv1.SetUpGeneralRoutes(v1, app)
	httpv1.SetUpJobSeekerRoutes(v1, app)
	httpv1.SetUpParentRoutes(v1, app)
	httpv1.SetUpEmployerRoutes(v1, app)
	httpv1.SetUpFinanceRoutes(v1, app.Controllers.GeneralControllers.FinanceController)
	httpv1.SetUpAdminRoutes(v1, app)
	httpv1.SetUpTicketRoutes(v1, app)
}
