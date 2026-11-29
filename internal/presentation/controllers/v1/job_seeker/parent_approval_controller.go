package jobseeker

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/internal/presentation/middleware"
)

type ParentApprovalController struct{ service usecase.ParentService }

func NewParentApprovalController(service usecase.ParentService) *ParentApprovalController {
	return &ParentApprovalController{service: service}
}

type JobSeekerParentRequest struct {
	FirstName string `json:"first_name" example:"Ali"`
	LastName  string `json:"last_name" example:"Ahmadi"`
	Phone     string `json:"phone" example:"09129876543"`
} // @name general.JobSeekerParentRequest

type RegisteredParentRequest struct {
	Phone string `json:"phone" binding:"required" example:"09129876543"`
} // @name general.RegisteredParentRequest

// InviteParent godoc
// @Summary Invite a new parent
// @Description Requires a verified job seeker login. Supply first_name, last_name and phone for an unregistered parent. Attempts to text the eight-character invitation code, valid for seven days. The response includes invitation_sms_sent and the code for manual sharing. Registered parents return 409; use the registered-parent endpoint instead. Repeating this request replaces the previous code. Only an existing parent connection blocks this API, returning 409: parent already connected.
// @Tags Job seekers
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body JobSeekerParentRequest true "Parent details"
// @Success 200 {object} usecase.ParentApprovalResult
// @Failure 400,401,409,500 {object} controllers.ErrorResponse
// @Router /job-seekers/parent-approval/invite [post]
func (c *ParentApprovalController) InviteParent(ctx *gin.Context) {
	seeker, ok := middleware.CurrentJobSeeker(ctx)
	if !ok {
		controllers.RespondErrorMessage(ctx, http.StatusUnauthorized, "errors.authenticationRequired")
		return
	}
	var in JobSeekerParentRequest
	if !shared.ReceiveAccountJSON(ctx, &in) {
		return
	}
	result, err := c.service.InviteParent(ctx.Request.Context(), seeker.ID, usecase.JobSeekerParentInput{FirstName: in.FirstName, LastName: in.LastName, Phone: in.Phone})
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusOK, result)
}

// LinkRegisteredParent godoc
// @Summary Request consent from an already registered parent
// @Description Requires job seeker login. Accepts only the parent's phone number. Creates a pending request that the parent must approve while signed in. If the parent is not registered, returns 400; use the invitation endpoint instead. If a parent is already connected, returns 409: parent already connected.
// @Tags Job seekers
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body RegisteredParentRequest true "Registered parent phone"
// @Success 200 {object} usecase.ParentApprovalResult
// @Failure 400,401,409,500 {object} controllers.ErrorResponse
// @Router /job-seekers/parent-approval/registered [post]
func (c *ParentApprovalController) LinkRegisteredParent(ctx *gin.Context) {
	seeker, ok := middleware.CurrentJobSeeker(ctx)
	if !ok {
		controllers.RespondErrorMessage(ctx, http.StatusUnauthorized, "errors.authenticationRequired")
		return
	}
	var in RegisteredParentRequest
	if !shared.ReceiveAccountJSON(ctx, &in) {
		return
	}
	result, err := c.service.LinkRegisteredParent(ctx.Request.Context(), seeker.ID, in.Phone)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusOK, result)
}

// ConnectionStatus godoc
// @Summary View the job seeker's parent connection status
// @Description Returns invitation_code and expires_at for an active, recoverable invitation belonging to the signed-in job seeker.
// @Tags Job seekers
// @Security BearerAuth
// @Produce json
// @Success 200 {object} usecase.ParentApprovalResult
// @Failure 401,500 {object} controllers.ErrorResponse
// @Router /job-seekers/parent-approval/request [get]
func (c *ParentApprovalController) ConnectionStatus(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	seeker, ok := middleware.CurrentJobSeeker(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
		return
	}
	result, err := c.service.ConnectionStatus(ctx.Request.Context(), seeker.ID)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusOK, result)
}
