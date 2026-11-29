package routes_test

import (
	"context"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/presentation/routes"
	"zedlancer/backend/wire"
)

func newTestRouter(controllers wire.GeneralControllers, auth usecase.JobSeekerAuthService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	routes.SetUpRoutes(router, &wire.Application{
		JobSeekerAuthService: auth,
		Controllers:          &wire.Controllers{GeneralControllers: &controllers},
	})
	return router
}

type jobSeekerAuthStub struct {
	usecase.JobSeekerAuthService
}

func (*jobSeekerAuthStub) Authenticate(_ context.Context, token string) (*entities.JobSeeker, error) {
	if token != "test-token" {
		return nil, domainerrors.ErrUnauthenticated
	}
	return &entities.JobSeeker{ID: 7}, nil
}
