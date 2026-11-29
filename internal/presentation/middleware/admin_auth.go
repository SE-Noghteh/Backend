package middleware

import (
	"github.com/gin-gonic/gin"
	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/presentation/controllers"
)

const adminContextKey = "authenticated_admin"

type AdminAuth struct{ service usecase.AdminService }

func NewAdminAuth(service usecase.AdminService) *AdminAuth { return &AdminAuth{service: service} }
func (m *AdminAuth) Require(ctx *gin.Context) {
	token, ok := BearerToken(ctx)
	if !ok {
		unauthorized(ctx)
		return
	}
	username, err := m.service.Authenticate(ctx.Request.Context(), token)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Set(adminContextKey, username)
	ctx.Header("Cache-Control", "no-store")
	ctx.Next()
}
func CurrentAdmin(ctx *gin.Context) string {
	value, _ := ctx.Get(adminContextKey)
	username, _ := value.(string)
	return username
}
