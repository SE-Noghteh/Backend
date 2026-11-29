package shared

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/presentation/controllers"
)

const MaxJSONBodyBytes = 16 * 1024

func ReceiveJSON(ctx *gin.Context, input any) bool {
	if err := controllers.ReceiveJSON(ctx, input, MaxJSONBodyBytes); err != nil {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidJSON")
		return false
	}
	return true
}

func ReceiveAccountJSON(ctx *gin.Context, input any) bool {
	ctx.Header("Cache-Control", "no-store")
	return ReceiveJSON(ctx, input)
}
