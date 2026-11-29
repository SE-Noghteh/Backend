package httpv1

import (
	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
)

func setUpPasswordResetRoutes(group *gin.RouterGroup, reset *shared.PasswordResetController, role enums.AccountRole) {
	group.POST("/forgot-password", reset.ForgotPassword(role))
	group.POST("/verify-reset-otp", reset.VerifyOTP(role))
	group.POST("/reset-password", reset.ResetPassword(role))
}
