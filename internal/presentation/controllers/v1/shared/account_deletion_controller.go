package shared

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/middleware"
)

type AccountDeletionController struct {
	service usecase.AccountDeletionService
}

func NewAccountDeletionController(service usecase.AccountDeletionService) *AccountDeletionController {
	return &AccountDeletionController{service: service}
}

type DeleteAccountRequest struct {
	Password string `json:"password" binding:"required" example:"your-current-password"`
}

type DeleteAccountResponse struct {
	Message string `json:"message" example:"Account deleted successfully"`
}

// DeleteParent godoc
// @Summary Delete your parent account with password confirmation
// @Description Permanently deletes the parent account and disconnects its job seekers. Existing access tokens become unusable.
// @Tags Parents
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body DeleteAccountRequest true "Current password"
// @Success 200 {object} DeleteAccountResponse
// @Failure 400,401,429,500 {object} controllers.ErrorResponse
// @Router /parents/me [delete]
func (c *AccountDeletionController) DeleteParent(ctx *gin.Context) {
	c.delete(ctx, enums.RoleParent)
}

// DeleteIndividualEmployer godoc
// @Summary Delete your individual employer account with password confirmation
// @Description Permanently deletes the account and its postings. Existing access tokens become unusable. Returns 409 when the wallet has a positive balance.
// @Tags Individual employers
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body DeleteAccountRequest true "Current password"
// @Success 200 {object} DeleteAccountResponse
// @Failure 400,401,409,429,500 {object} controllers.ErrorResponse
// @Router /individual-employers/me [delete]
func (c *AccountDeletionController) DeleteIndividualEmployer(ctx *gin.Context) {
	c.delete(ctx, enums.RoleIndividualEmployer)
}

// DeleteLegalEmployer godoc
// @Summary Delete your legal employer account with password confirmation
// @Description Permanently deletes the account and its postings. Existing access tokens become unusable. Returns 409 when the wallet has a positive balance.
// @Tags Legal employers
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body DeleteAccountRequest true "Current password"
// @Success 200 {object} DeleteAccountResponse
// @Failure 400,401,409,429,500 {object} controllers.ErrorResponse
// @Router /legal-employers/me [delete]
func (c *AccountDeletionController) DeleteLegalEmployer(ctx *gin.Context) {
	c.delete(ctx, enums.RoleLegalEmployer)
}

func (c *AccountDeletionController) delete(ctx *gin.Context, role enums.AccountRole) {
	ctx.Header("Cache-Control", "no-store")
	token, ok := middleware.BearerToken(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return
	}
	var in DeleteAccountRequest
	if !ReceiveAccountJSON(ctx, &in) {
		return
	}
	if err := c.service.Delete(ctx.Request.Context(), role, token, in.Password); err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusOK, DeleteAccountResponse{Message: controllers.Translate(ctx, "successMessage.accountDeleted")})
}
