package employer

import (
	"encoding/json"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/internal/presentation/middleware"
)

type EmployerJobPostingController struct {
	service usecase.EmployerJobPostingService
}

func NewEmployerJobPostingController(service usecase.EmployerJobPostingService) *EmployerJobPostingController {
	return &EmployerJobPostingController{service: service}
}

// CreateWork godoc
// @Summary Pay and publish a work posting
// @ID createWorkPosting
// @Description Debits the publication fee in whole toman and creates a published work posting in one transaction. Dates are Gregorian YYYY-MM-DD. With an HTTP client, multipart/form-data can include the same JSON in the posting text field and up to five files in repeated attachments fields (10 MiB each).
// @Tags Work postings
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body saveWorkPostingRequest true "Work posting"
// @Param Idempotency-Key header string false "Reuse the same key to retry the same request" maxlength(128)
// @Success 201 {object} entities.JobPostingPublication "Posting published"
// @Failure 402 {object} controllers.ErrorResponse "Insufficient wallet balance"
// @Failure 409 {object} controllers.ErrorResponse "Expired application deadline or idempotency key reused with different data"
// @Failure 400 {object} controllers.ErrorResponse "Invalid posting data"
// @Failure 401 {object} controllers.ErrorResponse "Valid employer token and verified phone required"
// @Failure 403 {object} controllers.ErrorResponse "Employer review is pending or rejected"
// @Failure 500 {object} controllers.ErrorResponse "Internal server error"
// @Header 401 {string} WWW-Authenticate "Bearer"
// @Failure 413 {object} controllers.ErrorResponse "Multipart request exceeds the upload limit"
// @Failure 503 {object} controllers.ErrorResponse "Attachment storage unavailable"
// @Router /employer/job-postings [post]
func (c *EmployerJobPostingController) CreateWork(ctx *gin.Context) {
	c.create(ctx, entities.WorkPosting)
}

// GetWork godoc
// @Summary Review your work posting
// @ID getWorkPosting
// @Description Returns your work posting and private attachment download URLs valid for five minutes. Requires a valid token for a phone-verified individual or legal employer with current admin approval.
// @Tags Work postings
// @Produce json
// @Security BearerAuth
// @Param id path int true "Posting ID" minimum(1)
// @Success 200 {object} usecase.JobPostingReview{details=workPostingDetailsRequest}
// @Failure 400 {object} controllers.ErrorResponse "Invalid posting ID"
// @Failure 401 {object} controllers.ErrorResponse "Valid employer token and verified phone required"
// @Failure 403 {object} controllers.ErrorResponse "Employer review is pending or rejected"
// @Failure 404 {object} controllers.ErrorResponse "Posting not found for this employer and posting type"
// @Failure 500 {object} controllers.ErrorResponse "Internal server error"
// @Failure 503 {object} controllers.ErrorResponse "Attachment storage unavailable"
// @Header 401 {string} WWW-Authenticate "Bearer"
// @Header 200 {string} Cache-Control "no-store"
// @Router /employer/job-postings/{id} [get]
func (c *EmployerJobPostingController) GetWork(ctx *gin.Context) {
	c.get(ctx, entities.WorkPosting)
}

// UpdateWork godoc
// @Summary Edit your work posting
// @ID updateWorkPosting
// @Description Replaces the work posting's title, description, and details. Existing attachments are updated through the attachment endpoint. Requires a valid token for a phone-verified individual or legal employer with current admin approval.
// @Tags Work postings
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Posting ID" minimum(1)
// @Param request body saveWorkPostingRequest true "Work posting"
// @Success 204 "Updated"
// @Failure 400 {object} controllers.ErrorResponse "Invalid posting ID or request data"
// @Failure 401 {object} controllers.ErrorResponse "Valid employer token and verified phone required"
// @Failure 403 {object} controllers.ErrorResponse "Employer review is pending or rejected"
// @Failure 404 {object} controllers.ErrorResponse "Posting not found for this employer and posting type"
// @Failure 500 {object} controllers.ErrorResponse "Internal server error"
// @Header 401 {string} WWW-Authenticate "Bearer"
// @Router /employer/job-postings/{id} [put]
func (c *EmployerJobPostingController) UpdateWork(ctx *gin.Context) {
	c.update(ctx, entities.WorkPosting)
}

// DeleteWork godoc
// @Summary Delete your work posting
// @ID deleteWorkPosting
// @Description Deletes your work posting and removes its attachments. Requires a valid token for a phone-verified individual or legal employer with current admin approval.
// @Tags Work postings
// @Produce json
// @Security BearerAuth
// @Param id path int true "Posting ID" minimum(1)
// @Success 204 "Deleted"
// @Failure 400 {object} controllers.ErrorResponse "Invalid posting ID"
// @Failure 401 {object} controllers.ErrorResponse "Valid employer token and verified phone required"
// @Failure 403 {object} controllers.ErrorResponse "Employer review is pending or rejected"
// @Failure 404 {object} controllers.ErrorResponse "Posting not found for this employer and posting type"
// @Failure 500 {object} controllers.ErrorResponse "Internal server error"
// @Header 401 {string} WWW-Authenticate "Bearer"
// @Router /employer/job-postings/{id} [delete]
func (c *EmployerJobPostingController) DeleteWork(ctx *gin.Context) {
	c.delete(ctx, entities.WorkPosting)
}

// CreateInternship godoc
// @Summary Pay and publish an internship posting
// @ID createInternshipPosting
// @Description Debits the publication fee in whole toman and creates a published internship posting in one transaction. Dates are Gregorian YYYY-MM-DD. The description defaults to responsibilities. For an unpaid internship, set has_monthly_stipend to false and omit monthly_stipend_toman or set it to zero.
// @Tags Internship postings
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body saveInternshipPostingRequest true "Internship posting"
// @Param Idempotency-Key header string false "Reuse the same key to retry the same request" maxlength(128)
// @Success 201 {object} entities.JobPostingPublication "Posting published"
// @Failure 402 {object} controllers.ErrorResponse "Insufficient wallet balance"
// @Failure 409 {object} controllers.ErrorResponse "Expired application deadline or idempotency key reused with different data"
// @Failure 400 {object} controllers.ErrorResponse "Invalid posting data"
// @Failure 401 {object} controllers.ErrorResponse "Valid employer token and verified phone required"
// @Failure 403 {object} controllers.ErrorResponse "Employer review is pending or rejected"
// @Failure 500 {object} controllers.ErrorResponse "Internal server error"
// @Header 401 {string} WWW-Authenticate "Bearer"
// @Router /employer/internship-postings [post]
func (c *EmployerJobPostingController) CreateInternship(ctx *gin.Context) {
	c.create(ctx, entities.InternshipPosting)
}

// GetInternship godoc
// @Summary Review your internship posting
// @ID getInternshipPosting
// @Description Returns your internship posting, including its scheduling and stipend terms. The attachments array is empty. Requires a valid token for a phone-verified individual or legal employer with current admin approval.
// @Tags Internship postings
// @Produce json
// @Security BearerAuth
// @Param id path int true "Posting ID" minimum(1)
// @Success 200 {object} usecase.JobPostingReview{details=internshipPostingDetailsRequest}
// @Failure 400 {object} controllers.ErrorResponse "Invalid posting ID"
// @Failure 401 {object} controllers.ErrorResponse "Valid employer token and verified phone required"
// @Failure 403 {object} controllers.ErrorResponse "Employer review is pending or rejected"
// @Failure 404 {object} controllers.ErrorResponse "Posting not found for this employer and posting type"
// @Failure 500 {object} controllers.ErrorResponse "Internal server error"
// @Header 401 {string} WWW-Authenticate "Bearer"
// @Header 200 {string} Cache-Control "no-store"
// @Router /employer/internship-postings/{id} [get]
func (c *EmployerJobPostingController) GetInternship(ctx *gin.Context) {
	c.get(ctx, entities.InternshipPosting)
}

// UpdateInternship godoc
// @Summary Edit your internship posting
// @ID updateInternshipPosting
// @Description Replaces the internship posting's title, description, and details. Dates are Gregorian YYYY-MM-DD. The description defaults to responsibilities. The example shows a paid internship. For an unpaid internship, set has_monthly_stipend to false and omit monthly_stipend_toman or set it to zero. Requires a valid token for a phone-verified individual or legal employer with current admin approval.
// @Tags Internship postings
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Posting ID" minimum(1)
// @Param request body saveInternshipPostingRequest true "Internship posting"
// @Success 204 "Updated"
// @Failure 400 {object} controllers.ErrorResponse "Invalid posting ID or request data"
// @Failure 401 {object} controllers.ErrorResponse "Valid employer token and verified phone required"
// @Failure 403 {object} controllers.ErrorResponse "Employer review is pending or rejected"
// @Failure 404 {object} controllers.ErrorResponse "Posting not found for this employer and posting type"
// @Failure 500 {object} controllers.ErrorResponse "Internal server error"
// @Header 401 {string} WWW-Authenticate "Bearer"
// @Router /employer/internship-postings/{id} [put]
func (c *EmployerJobPostingController) UpdateInternship(ctx *gin.Context) {
	c.update(ctx, entities.InternshipPosting)
}

// DeleteInternship godoc
// @Summary Delete your internship posting
// @ID deleteInternshipPosting
// @Description Deletes your internship posting. Requires a valid token for a phone-verified individual or legal employer with current admin approval.
// @Tags Internship postings
// @Produce json
// @Security BearerAuth
// @Param id path int true "Posting ID" minimum(1)
// @Success 204 "Deleted"
// @Failure 400 {object} controllers.ErrorResponse "Invalid posting ID"
// @Failure 401 {object} controllers.ErrorResponse "Valid employer token and verified phone required"
// @Failure 403 {object} controllers.ErrorResponse "Employer review is pending or rejected"
// @Failure 404 {object} controllers.ErrorResponse "Posting not found for this employer and posting type"
// @Failure 500 {object} controllers.ErrorResponse "Internal server error"
// @Header 401 {string} WWW-Authenticate "Bearer"
// @Router /employer/internship-postings/{id} [delete]
func (c *EmployerJobPostingController) DeleteInternship(ctx *gin.Context) {
	c.delete(ctx, entities.InternshipPosting)
}

func (c *EmployerJobPostingController) create(ctx *gin.Context, kind entities.JobPostingType) {
	token, ok := jobPostingToken(ctx)
	if !ok {
		return
	}
	if kind == entities.WorkPosting && ctx.ContentType() == "multipart/form-data" {
		c.createWorkWithAttachments(ctx, token)
		return
	}
	input, err := bindJobPosting(ctx, kind)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	c.publish(ctx, token, input, nil)
}

func (c *EmployerJobPostingController) createWorkWithAttachments(ctx *gin.Context, token string) {
	if !shared.ReceiveMultipart(ctx, usecase.MaxJobPostingAttachments*usecase.MaxJobPostingAttachmentBytes+2*maxPostingJSONBytes) {
		return
	}
	form := ctx.Request.MultipartForm
	defer form.RemoveAll()
	posting := form.Value["posting"]
	if len(form.Value) != 1 || len(posting) != 1 || len(posting[0]) > maxPostingJSONBytes {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidJobPosting")
		return
	}
	decoder := json.NewDecoder(strings.NewReader(posting[0]))
	decoder.DisallowUnknownFields()
	input, err := decodePostingInput(decoder, entities.WorkPosting)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	files, closeFiles, ok := openPostingAttachments(ctx)
	defer closeFiles()
	if ok {
		c.publish(ctx, token, input, files)
	}
}

func (c *EmployerJobPostingController) publish(ctx *gin.Context, token string, input usecase.SaveJobPosting, files []ports.UploadFile) {
	receipt, err := c.service.Create(ctx.Request.Context(), token, ctx.GetHeader("Idempotency-Key"), input, files)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondJSON(ctx, http.StatusCreated, receipt)
}

func (c *EmployerJobPostingController) get(ctx *gin.Context, kind entities.JobPostingType) {
	token, id, ok := jobPostingAccess(ctx)
	if !ok {
		return
	}
	posting, err := c.service.Get(ctx.Request.Context(), token, id, kind)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondJSON(ctx, http.StatusOK, posting)
}

func (c *EmployerJobPostingController) update(ctx *gin.Context, kind entities.JobPostingType) {
	token, id, ok := jobPostingAccess(ctx)
	if !ok {
		return
	}
	input, err := bindJobPosting(ctx, kind)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	if err := c.service.Update(ctx.Request.Context(), token, id, input); err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondNoContent(ctx)
}

func (c *EmployerJobPostingController) delete(ctx *gin.Context, kind entities.JobPostingType) {
	token, id, ok := jobPostingAccess(ctx)
	if !ok {
		return
	}
	if err := c.service.Delete(ctx.Request.Context(), token, id, kind); err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondNoContent(ctx)
}

// ReplaceAttachments godoc
// @Summary Replace work advertisement attachments
// @ID replaceWorkPostingAttachments
// @Description Replaces all attachments on your work posting. Send up to five PDF, PNG, or JPEG files by repeating the attachments multipart field. Each file may be up to 10 MiB. Swagger UI provides one file picker. Use an HTTP client that can repeat multipart fields to upload multiple files together. An empty multipart form clears the attachments. Requires a valid token for a phone-verified individual or legal employer with current admin approval.
// @Tags Work postings
// @Accept multipart/form-data
// @Produce json
// @Security BearerAuth
// @Param id path int true "Job posting ID" minimum(1)
// @Param attachments formData file false "Attachment; repeat the field for multiple files"
// @Success 204 "Attachments replaced"
// @Failure 400 {object} controllers.ErrorResponse "Invalid posting ID or request data"
// @Failure 401 {object} controllers.ErrorResponse "Valid employer token and verified phone required"
// @Failure 403 {object} controllers.ErrorResponse "Employer review is pending or rejected"
// @Failure 404 {object} controllers.ErrorResponse "Posting not found for this employer and posting type"
// @Failure 413 {object} controllers.ErrorResponse "Multipart request exceeds the upload limit"
// @Failure 500 {object} controllers.ErrorResponse "Internal server error"
// @Failure 503 {object} controllers.ErrorResponse "Attachment storage unavailable"
// @Header 401 {string} WWW-Authenticate "Bearer"
// @Router /employer/job-postings/{id}/attachments [put]
func (c *EmployerJobPostingController) ReplaceAttachments(ctx *gin.Context) {
	token, id, ok := jobPostingAccess(ctx)
	if !ok || !shared.ReceiveMultipart(ctx, usecase.MaxJobPostingAttachments*usecase.MaxJobPostingAttachmentBytes+128*1024) {
		return
	}
	defer ctx.Request.MultipartForm.RemoveAll()
	if len(ctx.Request.MultipartForm.Value) > 0 {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidAttachments")
		return
	}
	files, closeFiles, ok := openPostingAttachments(ctx)
	defer closeFiles()
	if !ok {
		return
	}
	if err := c.service.ReplaceAttachments(ctx.Request.Context(), token, id, files); err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondNoContent(ctx)
}

func openPostingAttachments(ctx *gin.Context) ([]ports.UploadFile, func(), bool) {
	fields := ctx.Request.MultipartForm.File
	headers := fields["attachments"]
	var opened []multipart.File
	closeFiles := func() {
		for _, file := range opened {
			file.Close()
		}
	}
	if len(headers) > usecase.MaxJobPostingAttachments || (len(fields) != 0 && (len(fields) != 1 || len(headers) == 0)) {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidAttachments")
		return nil, closeFiles, false
	}
	files := make([]ports.UploadFile, 0, len(headers))
	for _, header := range headers {
		file, err := header.Open()
		if err != nil {
			controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.openAttachment")
			return nil, closeFiles, false
		}
		opened = append(opened, file)
		files = append(files, ports.UploadFile{Name: header.Filename, Body: file})
	}
	return files, closeFiles, true
}

func jobPostingToken(ctx *gin.Context) (string, bool) {
	token, ok := middleware.BearerToken(ctx)
	if !ok {
		ctx.Header("WWW-Authenticate", "Bearer")
		controllers.RespondErrorMessage(ctx, http.StatusUnauthorized, "errors.bearerRequired")
	}
	return token, ok
}

func jobPostingAccess(ctx *gin.Context) (string, uint64, bool) {
	token, ok := jobPostingToken(ctx)
	if !ok {
		return "", 0, false
	}
	id, err := controllers.ReceiveUintParam(ctx, "id", 64)
	if err != nil || id == 0 {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidPostingID")
		return "", 0, false
	}
	return token, id, true
}

// ListOwnedPostings godoc
// @Summary List the signed-in employer's postings
// @ID listEmployerPostings
// @Description Lists the employer's work and internship postings in all statuses, newest first. Accepts individual and legal employer tokens.
// @Tags Employer postings
// @Security BearerAuth
// @Produce json
// @Param opportunity_type query string false "Posting type" Enums(work, internship)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Number of postings to skip" minimum(0) default(0)
// @Success 200 {object} entities.EmployerPostingPage
// @Failure 400,401,500 {object} controllers.ErrorResponse
// @Router /employer/postings [get]
func (c *EmployerJobPostingController) ListOwnedPostings(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	token, ok := jobPostingToken(ctx)
	if !ok {
		return
	}
	var filters entities.EmployerPostingFilters
	if err := ctx.ShouldBindQuery(&filters); err != nil {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidJobPosting")
		return
	}
	page, err := c.service.ListOwned(ctx.Request.Context(), token, filters)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusOK, page)
}
