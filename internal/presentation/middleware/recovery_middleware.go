package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/bootstrap"
	"zedlancer/backend/internal/presentation/controllers"
)

func RecoveryMiddleware() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(ctx *gin.Context, recovered any) {
		if err, ok := recovered.(error); ok {
			controllers.RespondError(ctx, err)
			return
		}
		slog.Error("HTTP panic recovered", "type", fmt.Sprintf("%T", recovered), "stack", string(debug.Stack()))
		controllers.RespondErrorMessage(ctx, http.StatusInternalServerError, bootstrap.Run().Constants.ErrorTags.Generic)
	})
}
