package shared

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/exceptions"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/presentation/controllers"
)

func workflowTarget(ctx *gin.Context, name string) (uint64, bool) {
	target, err := controllers.ReceiveUintParam(ctx, name, 63)
	if err != nil || target == 0 {
		controllers.RespondError(ctx, domainerrors.ErrInvalidJobApplication)
		return 0, false
	}
	return target, true
}

func (c *WorkAgreementController) workflowMutation(ctx *gin.Context, op entities.AgreementOperation, command entities.AgreementCommand, body any, targetParam string, status int) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	if targetParam != "" {
		command.TargetID, ok = workflowTarget(ctx, targetParam)
		if !ok {
			return
		}
	}
	if body != nil {
		limit := int64(MaxJSONBodyBytes)
		if op == entities.ReviseInternshipAgreement {
			limit = 128 * 1024
		}
		if err := controllers.ReceiveJSON(ctx, body, limit); err != nil {
			controllers.RespondError(ctx, exceptions.NewBindingError(err))
			return
		}
	}
	result, err := c.service.ApplyWorkflow(ctx.Request.Context(), token, id, op, command)
	respondJobApplication(ctx, status, result, err)
}

func (c *WorkAgreementController) workflowResource(ctx *gin.Context, project func(*entities.AgreementWorkflow) any) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	workflow, err := c.service.Workflow(ctx.Request.Context(), token, id)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	respondJobApplication(ctx, http.StatusOK, project(workflow), nil)
}

// @Summary Propose a new agreement version
// @Tags Internship agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Accept json
// @Param request body entities.AgreementChangeInput true "Request"
// @Success 201 {object} entities.AgreementChangeRequest
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/change-requests [post]
func (c *WorkAgreementController) ProposeChange(ctx *gin.Context) {
	var input entities.AgreementChangeInput
	c.workflowMutation(ctx, entities.ProposeAgreementChange, entities.AgreementCommand{Change: &input}, &input, "", http.StatusCreated)
}

// @Summary Decide an agreement change request
// @Tags Internship agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param requestId path int true "Resource ID" minimum(1)
// @Accept json
// @Param request body entities.AgreementDecisionInput true "Request"
// @Success 200 {object} entities.AgreementChangeRequest
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/change-requests/{requestId}/decision [put]
func (c *WorkAgreementController) DecideChange(ctx *gin.Context) {
	var input entities.AgreementDecisionInput
	c.workflowMutation(ctx, entities.DecideAgreementChange, entities.AgreementCommand{Decision: &input}, &input, "requestId", http.StatusOK)
}

// @Summary Submit the current internship deliverable
// @Tags Internship execution
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Accept json
// @Description Internship submissions include the current stage_id and an activity report. For stages that require a platform file, use multipart/form-data with a delivery JSON text field and up to five attachments fields (PDF, PNG or JPEG).
// @Param request body entities.AgreementDeliveryInput true "JSON delivery"
// @Success 201 {object} entities.AgreementDelivery
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /job-seekers/contracts/{id}/deliveries [post]
func (c *WorkAgreementController) SubmitDelivery(ctx *gin.Context) {
	c.submitDelivery(ctx, entities.SubmitAgreementDelivery)
}

// @Summary Record an onsite or external delivery
// @Tags Internship execution
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Accept json
// @Description Also accepts multipart/form-data with a delivery JSON text field and up to five attachments fields (PDF, PNG or JPEG).
// @Param request body entities.AgreementDeliveryInput true "JSON delivery"
// @Success 201 {object} entities.AgreementDelivery
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /employer/contracts/{id}/delivery-receipts [post]
func (c *WorkAgreementController) RecordReceipt(ctx *gin.Context) {
	c.submitDelivery(ctx, entities.RecordAgreementReceipt)
}

// @Summary Approve, request revisions, or reject a delivery
// @Tags Internship execution
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param deliveryId path int true "Resource ID" minimum(1)
// @Accept json
// @Param request body entities.AgreementDecisionInput true "Request"
// @Success 200 {object} entities.AgreementDelivery
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /employer/contracts/{id}/deliveries/{deliveryId}/decision [put]
func (c *WorkAgreementController) DecideDelivery(ctx *gin.Context) {
	var input entities.AgreementDecisionInput
	c.workflowMutation(ctx, entities.DecideAgreementDelivery, entities.AgreementCommand{Decision: &input}, &input, "deliveryId", http.StatusOK)
}

// @Summary Cancel the agreement as the job seeker after the payment deadline
// @Tags Internship funding
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Accept json
// @Param request body entities.AgreementReasonInput true "Request"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /job-seekers/contracts/{id}/cancellation [put]
func (c *WorkAgreementController) CancelBySeeker(ctx *gin.Context) {
	var input entities.AgreementReasonInput
	var body any
	if ctx.Request.ContentLength != 0 {
		body = &input
	}
	c.workflowMutation(ctx, entities.CancelAgreementBySeeker, entities.AgreementCommand{Reason: &input}, body, "", http.StatusOK)
}

// @Summary Report an agreement problem
// @Tags Internship execution
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Accept json
// @Param request body entities.AgreementReportInput true "Request"
// @Success 201 {object} entities.AgreementReport
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/reports [post]
func (c *WorkAgreementController) ReportProblem(ctx *gin.Context) {
	var input entities.AgreementReportInput
	c.workflowMutation(ctx, entities.ReportAgreementProblem, entities.AgreementCommand{Report: &input}, &input, "", http.StatusCreated)
}

// @Summary Open a dispute
// @Tags Internship execution
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Accept json
// @Param request body entities.AgreementReasonInput true "Request"
// @Success 201 {object} entities.AgreementDispute
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/disputes [post]
func (c *WorkAgreementController) OpenDispute(ctx *gin.Context) {
	var input entities.AgreementReasonInput
	c.workflowMutation(ctx, entities.OpenAgreementDispute, entities.AgreementCommand{Reason: &input}, &input, "", http.StatusCreated)
}

// @Summary Resolve an agreement dispute as an admin
// @Tags Admin
// @Security BearerAuth
// @Produce json
// @Param id path int true "Dispute ID" minimum(1)
// @Accept json
// @Param request body entities.AgreementDecisionInput true "Request"
// @Success 200 {object} entities.AgreementDispute
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /admin/disputes/{id}/decision [put]
func (c *WorkAgreementController) DecideDispute(ctx *gin.Context) {
	var input entities.AgreementDecisionInput
	c.workflowMutation(ctx, entities.DecideAgreementDispute, entities.AgreementCommand{Decision: &input}, &input, "", http.StatusOK)
}

// @Summary Settle an approved contract to wallets or record an external payout
// @Description Use destination wallet to credit the approved funds to the owners' finance balances. Use external to record a verified transfer already made outside the platform. Returns AgreementInstallment for installment_id, AgreementChangeRequest for change_request_id, or AgreementSettlement when neither ID is supplied.
// @x-response-variants {"installment_id":{"$ref":"#/definitions/entities.AgreementInstallment"},"change_request_id":{"$ref":"#/definitions/entities.AgreementChangeRequest"},"default":{"$ref":"#/definitions/entities.AgreementSettlement"}}
// @Tags Internship completion
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Accept json
// @Param request body entities.AgreementSettlementInput true "Request"
// @Success 200 {object} object "Installment, change request, or settlement"
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /admin/contracts/{id}/settlement [post]
func (c *WorkAgreementController) RecordSettlement(ctx *gin.Context) {
	var input entities.AgreementSettlementInput
	c.workflowMutation(ctx, entities.RecordAgreementSettlement, entities.AgreementCommand{Settlement: &input}, &input, "", http.StatusOK)
}

// @Summary Rate the other party after completion
// @Tags Internship completion
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Accept json
// @Param request body entities.AgreementRatingInput true "Request"
// @Success 201 {object} entities.AgreementRating
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/ratings [post]
func (c *WorkAgreementController) RateAgreement(ctx *gin.Context) {
	var input entities.AgreementRatingInput
	c.workflowMutation(ctx, entities.RateAgreement, entities.AgreementCommand{Rating: &input}, &input, "", http.StatusCreated)
}

// @Summary List agreement change requests
// @Tags Internship agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {array} entities.AgreementChangeRequest
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/change-requests [get]
func (c *WorkAgreementController) ChangeRequests(ctx *gin.Context) {
	c.workflowResource(ctx, func(flow *entities.AgreementWorkflow) any { return flow.Changes })
}

// @Summary List agreement versions
// @Tags Internship agreements
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {array} entities.AgreementVersion
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/versions [get]
func (c *WorkAgreementController) Versions(ctx *gin.Context) {
	c.workflowResource(ctx, func(flow *entities.AgreementWorkflow) any { return flow.Versions })
}

// @Summary List agreement delivery versions
// @Tags Internship execution
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {array} entities.AgreementDelivery
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/deliveries [get]
func (c *WorkAgreementController) Deliveries(ctx *gin.Context) {
	c.workflowResource(ctx, func(flow *entities.AgreementWorkflow) any { return flow.Deliveries })
}

// @Summary List reports for an agreement
// @Tags Internship execution
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {array} entities.AgreementReport
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/reports [get]
func (c *WorkAgreementController) Reports(ctx *gin.Context) {
	c.workflowResource(ctx, func(flow *entities.AgreementWorkflow) any { return flow.Reports })
}

// @Summary Get the current settlement
// @Tags Internship completion
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} entities.AgreementSettlement
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/settlement [get]
func (c *WorkAgreementController) Settlement(ctx *gin.Context) {
	c.workflowResource(ctx, func(flow *entities.AgreementWorkflow) any { return flow.Settlement })
}

// @Summary List agreement ratings
// @Tags Internship completion
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {array} entities.AgreementRating
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/ratings [get]
func (c *WorkAgreementController) Ratings(ctx *gin.Context) {
	c.workflowResource(ctx, func(flow *entities.AgreementWorkflow) any { return flow.Ratings })
}

// @Summary Get the current dispute
// @Tags Internship execution
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} entities.AgreementDispute
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/disputes [get]
func (c *WorkAgreementController) Disputes(ctx *gin.Context) {
	c.workflowResource(ctx, func(flow *entities.AgreementWorkflow) any { return flow.Dispute })
}

// @Summary Get an internship payment schedule
// @Tags Internship funding
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Success 200 {object} entities.AgreementPaymentSchedule
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/payment-schedule [get]
func (c *WorkAgreementController) PaymentSchedule(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	schedule, err := c.service.PaymentSchedule(ctx.Request.Context(), token, id)
	respondJobApplication(ctx, http.StatusOK, schedule, err)
}

// @Summary Create checkout for an internship installment
// @Tags Internship funding
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param installmentId path int true "Resource ID" minimum(1)
// @Param Idempotency-Key header string true "Stable payment attempt key" maxlength(128)
// @Success 200 {object} entities.WorkPayment
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /employer/contracts/{id}/installments/{installmentId}/payments [post]
func (c *WorkAgreementController) PayInstallment(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	target, ok := workflowTarget(ctx, "installmentId")
	if !ok {
		return
	}
	payment, err := c.service.PayInstallment(ctx.Request.Context(), token, id, target, ctx.GetHeader("Idempotency-Key"))
	respondJobApplication(ctx, http.StatusOK, payment, err)
}

// @Summary Create checkout for the difference on an approved internship agreement change
// @Tags Internship funding
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param requestId path int true "Resource ID" minimum(1)
// @Param Idempotency-Key header string true "Stable payment attempt key" maxlength(128)
// @Success 200 {object} entities.WorkPayment
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /employer/contracts/{id}/change-requests/{requestId}/payments [post]
func (c *WorkAgreementController) PayChange(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	target, ok := workflowTarget(ctx, "requestId")
	if !ok {
		return
	}
	payment, err := c.service.PayChange(ctx.Request.Context(), token, id, target, ctx.GetHeader("Idempotency-Key"))
	respondJobApplication(ctx, http.StatusOK, payment, err)
}

func (c *WorkAgreementController) submitDelivery(ctx *gin.Context, op entities.AgreementOperation) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	var input entities.AgreementDeliveryInput
	var files []ports.UploadFile
	if ctx.ContentType() == "multipart/form-data" {
		if !ReceiveMultipart(ctx, usecase.MaxJobPostingAttachments*usecase.MaxJobPostingAttachmentBytes+128*1024) {
			return
		}
		form := ctx.Request.MultipartForm
		defer form.RemoveAll()
		values := form.Value["delivery"]
		if len(form.Value) != 1 || len(values) != 1 || len(values[0]) > MaxJSONBodyBytes {
			controllers.RespondError(ctx, exceptions.NewFieldError("delivery", "required"))
			return
		}
		if err := json.Unmarshal([]byte(values[0]), &input); err != nil {
			controllers.RespondError(ctx, exceptions.NewBindingError(err))
			return
		}
		if err := binding.Validator.ValidateStruct(&input); err != nil {
			controllers.RespondError(ctx, exceptions.NewBindingError(err))
			return
		}
		if len(form.File) != 1 || len(form.File["attachments"]) == 0 || len(form.File["attachments"]) > usecase.MaxJobPostingAttachments {
			controllers.RespondError(ctx, domainerrors.ErrInvalidUpload)
			return
		}
		var opened MultipartFiles
		defer opened.Close()
		for _, header := range form.File["attachments"] {
			file, err := header.Open()
			if err != nil {
				controllers.RespondError(ctx, domainerrors.ErrInvalidUpload)
				return
			}
			opened.closers = append(opened.closers, file)
			files = append(files, ports.UploadFile{Name: header.Filename, Body: file})
		}
	} else if err := controllers.ReceiveJSON(ctx, &input, MaxJSONBodyBytes); err != nil {
		controllers.RespondError(ctx, exceptions.NewBindingError(err))
		return
	}
	delivery, err := c.service.SubmitDelivery(ctx.Request.Context(), token, id, op, input, files)
	respondJobApplication(ctx, http.StatusCreated, delivery, err)
}

// @Summary Get a private internship or historical work attachment download URL
// @Tags Internship execution
// @Security BearerAuth
// @Produce json
// @Param id path int true "Contract ID" minimum(1)
// @Param deliveryId path int true "Delivery ID" minimum(1)
// @Param attachmentId path int true "Attachment ID" minimum(1)
// @Success 200 {object} DocumentURLResponse
// @Failure 400,401,404,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/deliveries/{deliveryId}/attachments/{attachmentId} [get]
func (c *WorkAgreementController) AttachmentURL(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	deliveryID, ok := workflowTarget(ctx, "deliveryId")
	if !ok {
		return
	}
	attachmentID, ok := workflowTarget(ctx, "attachmentId")
	if !ok {
		return
	}
	url, err := c.service.AgreementAttachmentURL(ctx.Request.Context(), token, id, deliveryID, attachmentID)
	respondJobApplication(ctx, http.StatusOK, DocumentURLResponse{URL: url, ExpiresIn: 300}, err)
}

// @Summary Sign the approved internship contract
// @Description The employer and intern each sign the approved revision. Parent approval is required first for minors. The second signature finalizes the contract and opens funding for paid internships.
// @Tags Internship agreements
// @Security BearerAuth
// @Produce json
// @Accept json
// @Param id path int true "Contract ID" minimum(1)
// @Param request body entities.InternshipSignatureInput true "Approved revision"
// @Success 200 {object} entities.WorkAgreement
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /contracts/{id}/internship-signature [put]
func (c *WorkAgreementController) SignInternship(ctx *gin.Context) {
	var input entities.InternshipSignatureInput
	c.workflowMutation(ctx, entities.SignInternshipAgreement, entities.AgreementCommand{Signature: &input}, &input, "", http.StatusOK)
}
