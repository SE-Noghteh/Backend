package httpv1

import (
	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
)

func setUpSignupReviewRoutes(group *gin.RouterGroup, controller *shared.SignupReviewController, role enums.AccountRole, maxBytes int64) {
	group.GET("/signup", controller.Form(role))
	group.PUT("/signup", controller.Resubmit(role, maxBytes))
	group.GET("/signup/status", controller.Status(role))
}
