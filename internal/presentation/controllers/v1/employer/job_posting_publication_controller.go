package employer

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/presentation/controllers"
)

// QuotePublication godoc
// @Summary Preview the publication fee and employer wallet balance
// @Description Applies to work and internship postings. Amounts are in whole toman. Balance after payment is null when funds are insufficient.
// @Tags Work postings,Internship postings
// @Produce json
// @Security BearerAuth
// @Success 200 {object} entities.JobPostingPublicationQuote
// @Failure 401,403,500 {object} controllers.ErrorResponse
// @Router /employer/posting-publication [get]
func (c *EmployerJobPostingController) QuotePublication(ctx *gin.Context) {
	token, ok := jobPostingToken(ctx)
	if !ok {
		return
	}
	quote, err := c.service.QuotePublication(ctx.Request.Context(), token)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondJSON(ctx, http.StatusOK, quote)
}
