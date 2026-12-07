package shared

import (
	"net/http"

	"github.com/gin-gonic/gin"

	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/middleware"
)

// @Summary Read an application and the applicant's matching skills and related portfolio preview
// @Description Available to the posting owner. Returns the application message, match percentage, applicant summary and up to three portfolio items whose skills overlap with the posting.
// @Tags Job applications
// @Security BearerAuth
// @Param id path int true "Application ID" minimum(1)
// @Success 200 {object} entities.EmployerApplicantApplication
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /employer/applications/{id} [get]
func (c *JobApplicationController) GetEmployerApplication(ctx *gin.Context) {
	token, id, ok := employerApplicantParams(ctx)
	if !ok {
		return
	}
	application, err := c.service.GetEmployerApplication(ctx.Request.Context(), token, id)
	respondJobApplication(ctx, http.StatusOK, application, err)
}

// @Summary Read the applicant's resume summary
// @Description Returns About Me, completed collaboration statistics, passport skills, profile skills and the three most recent completed collaborations. The rating averages employer ratings. On-time delivery counts completed agreements with a known approved delivery date and deadline. Both metrics are null without observations.
// @Tags Job applications
// @Security BearerAuth
// @Param id path int true "Application ID" minimum(1)
// @Success 200 {object} entities.EmployerApplicantResume
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /employer/applications/{id}/resume [get]
func (c *JobApplicationController) GetEmployerApplicantResume(ctx *gin.Context) {
	token, id, ok := employerApplicantParams(ctx)
	if !ok {
		return
	}
	resume, err := c.service.GetEmployerApplicantResume(ctx.Request.Context(), token, id)
	respondJobApplication(ctx, http.StatusOK, resume, err)
}

// @Summary List the applicant's portfolio items
// @Description Lists portfolio items the applicant added, with temporary download URLs for uploaded files. Available to the posting owner.
// @Tags Job applications
// @Security BearerAuth
// @Param id path int true "Application ID" minimum(1)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Page offset" minimum(0) default(0)
// @Success 200 {object} entities.PassportPortfolioList
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /employer/applications/{id}/portfolio [get]
func (c *JobApplicationController) GetEmployerApplicantPortfolio(ctx *gin.Context) {
	token, id, ok := employerApplicantParams(ctx)
	if !ok {
		return
	}
	var page struct {
		Limit  int `form:"limit,default=20" binding:"min=1,max=100"`
		Offset int `form:"offset" binding:"min=0"`
	}
	if err := controllers.ReceiveQuery(ctx, &page); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return
	}
	portfolio, err := c.service.GetEmployerApplicantPortfolio(ctx.Request.Context(), token, id, page.Limit, page.Offset)
	respondJobApplication(ctx, http.StatusOK, portfolio, err)
}

func employerApplicantParams(ctx *gin.Context) (string, uint64, bool) {
	token, ok := middleware.BearerToken(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return "", 0, false
	}
	id, err := controllers.ReceiveUintParam(ctx, "id", 63)
	if err != nil || id == 0 {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return "", 0, false
	}
	return token, id, true
}
