package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/presentation/controllers"
)

const jobSeekerContextKey = "authenticated_job_seeker"

type JobSeekerAuth struct{ service usecase.JobSeekerAuthService }

func NewJobSeekerAuth(service usecase.JobSeekerAuthService) *JobSeekerAuth {
	return &JobSeekerAuth{service: service}
}

func (m *JobSeekerAuth) Require(ctx *gin.Context) {
	token, ok := BearerToken(ctx)
	if !ok {
		ctx.Header("WWW-Authenticate", "Bearer")
		controllers.RespondErrorMessage(ctx, http.StatusUnauthorized, "errors.bearerRequired")
		return
	}
	seeker, err := m.service.Authenticate(ctx.Request.Context(), token)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Set(jobSeekerContextKey, seeker)
	ctx.Next()
}

func BearerToken(ctx *gin.Context) (string, bool) {
	parts := strings.Fields(ctx.GetHeader("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	return parts[1], true
}

func unauthorized(ctx *gin.Context) {
	controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
}

func CurrentJobSeeker(ctx *gin.Context) (*entities.JobSeeker, bool) {
	value, exists := ctx.Get(jobSeekerContextKey)
	if !exists {
		return nil, false
	}
	seeker, ok := value.(*entities.JobSeeker)
	return seeker, ok && seeker != nil
}
