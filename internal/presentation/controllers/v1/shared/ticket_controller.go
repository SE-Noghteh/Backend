package shared

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"zedlancer/backend/internal/application/service"
	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/middleware"
)

type TicketController struct{ service *service.TicketService }

func NewTicketController(service *service.TicketService) *TicketController {
	return &TicketController{service: service}
}

type ticketCreateRequest struct {
	Category      entities.TicketCategory      `json:"category" form:"category"`
	ReferenceKind entities.TicketReferenceKind `json:"reference_kind" form:"reference_kind"`
	ReferenceID   uint64                       `json:"reference_id" form:"reference_id"`
	Message       string                       `json:"message" form:"message"`
}

type ticketMessageRequest struct {
	Message string `json:"message" form:"message"`
}

type ticketStatusRequest struct {
	Status entities.TicketStatus `json:"status" enums:"open,closed"`
}

type ticketCategoriesResponse struct {
	Categories []entities.TicketCategoryOption `json:"categories"`
}

type ticketDownloadResponse struct {
	URL string `json:"url"`
}

// @Summary List ticket categories
// @Description Available to job seekers and employers. Only collaboration and internship require a related item.
// @Tags Ticket
// @Security BearerAuth
// @Produce json
// @Success 200 {object} ticketCategoriesResponse
// @Failure 401 {object} controllers.ErrorResponse
// @Router /tickets/categories [get]
func (c *TicketController) Categories(ctx *gin.Context) {
	token, ok := ticketToken(ctx)
	if !ok {
		return
	}
	categories, err := c.service.Categories(ctx.Request.Context(), token)
	respondTicket(ctx, http.StatusOK, ticketCategoriesResponse{Categories: categories}, err)
}

// @Summary List related collaborations or internships for a ticket
// @Description Includes agreements in all stages for their participants and the signed-in employer's own postings in any status. Use the selected kind and ID when creating the ticket.
// @Tags Ticket
// @Security BearerAuth
// @Produce json
// @Param category path string true "Ticket category" Enums(collaboration,internship)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Offset" minimum(0) default(0)
// @Success 200 {object} entities.TicketOptionsPage
// @Failure 400,401 {object} controllers.ErrorResponse
// @Router /tickets/options/{category} [get]
func (c *TicketController) Options(ctx *gin.Context) {
	token, ok := ticketToken(ctx)
	if !ok {
		return
	}
	params, ok := ticketListParams(ctx)
	if !ok {
		return
	}
	out, err := c.service.Options(ctx.Request.Context(), token, entities.TicketCategory(ctx.Param("category")), params.Limit, params.Offset)
	respondTicket(ctx, http.StatusOK, out, err)
}

// @Summary Create a ticket with its first message
// @Description Job seekers and employers can create tickets. Only collaboration and internship require reference_kind and reference_id from the options API. Use repeated attachments fields for up to five files. JSON with the same fields is accepted when sending text alone.
// @Tags Ticket
// @Security BearerAuth
// @Accept mpfd
// @Produce json
// @Param category formData string true "Ticket category" Enums(collaboration,internship,account,postings_and_applications,wallet,report,technical,other)
// @Param reference_kind formData string false "Kind from the selected option" Enums(agreement,posting)
// @Param reference_id formData int false "ID from the selected option" minimum(1)
// @Param message formData string true "First message" maxlength(5000)
// @Param attachments formData file false "Optional PDF, PNG, or JPEG, up to 10 MiB per file"
// @Success 201 {object} entities.TicketThread
// @Failure 400,401,404,413,503 {object} controllers.ErrorResponse
// @Router /tickets [post]
func (c *TicketController) Create(ctx *gin.Context) {
	token, ok := ticketToken(ctx)
	if !ok {
		return
	}
	var input ticketCreateRequest
	files, closeFiles, ok := ticketInput(ctx, &input)
	defer closeFiles()
	if !ok {
		return
	}
	ref := entities.TicketReference{Kind: input.ReferenceKind, ID: input.ReferenceID}
	out, err := c.service.Create(ctx.Request.Context(), token, input.Category, ref, input.Message, files)
	respondTicket(ctx, http.StatusCreated, out, err)
}

// @Summary List my tickets
// @Tags Ticket
// @Security BearerAuth
// @Produce json
// @Param status query string false "Status filter" Enums(open,answered,closed)
// @Param category query string false "Category filter" Enums(collaboration,internship,account,postings_and_applications,wallet,report,technical,other)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Offset" minimum(0) default(0)
// @Success 200 {object} entities.TicketPage
// @Failure 400,401 {object} controllers.ErrorResponse
// @Router /tickets [get]
func (c *TicketController) List(ctx *gin.Context) { c.list(ctx, false) }

// @Summary List tickets for support staff
// @Tags Ticket
// @Security BearerAuth
// @Produce json
// @Param status query string false "Status filter" Enums(open,answered,closed)
// @Param category query string false "Category filter" Enums(collaboration,internship,account,postings_and_applications,wallet,report,technical,other)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Offset" minimum(0) default(0)
// @Success 200 {object} entities.TicketPage
// @Failure 400,401 {object} controllers.ErrorResponse
// @Router /admin/tickets [get]
func (c *TicketController) AdminList(ctx *gin.Context) { c.list(ctx, true) }

func (c *TicketController) list(ctx *gin.Context, admin bool) {
	token, ok := ticketToken(ctx)
	if !ok {
		return
	}
	params, ok := ticketListParams(ctx)
	if !ok {
		return
	}
	out, err := c.service.List(ctx.Request.Context(), token, params, admin)
	respondTicket(ctx, http.StatusOK, out, err)
}

func ticketListParams(ctx *gin.Context) (entities.TicketListFilter, bool) {
	params := entities.TicketListFilter{Limit: 20}
	if err := controllers.ReceiveQuery(ctx, &params); err != nil || params.Limit < 1 {
		controllers.RespondError(ctx, domainerrors.ErrInvalidTicket)
		return params, false
	}
	return params, true
}

// @Summary Read a ticket and its message history
// @Description Available to the creator and admin. Returns the latest messages in chronological order. Use next_before_id to load an older page.
// @Tags Ticket
// @Security BearerAuth
// @Produce json
// @Param id path int true "Ticket ID" minimum(1)
// @Param before_id query int false "Read messages older than this ID" minimum(1)
// @Param limit query int false "Message page size" minimum(1) maximum(100) default(50)
// @Success 200 {object} entities.TicketThread
// @Failure 400,401,404 {object} controllers.ErrorResponse
// @Router /tickets/{id} [get]
func (c *TicketController) Thread(ctx *gin.Context) {
	token, id, ok := ticketAccess(ctx)
	if !ok {
		return
	}
	params := struct {
		Before uint64 `form:"before_id"`
		Limit  int    `form:"limit" binding:"min=1,max=100"`
	}{Limit: 50}
	if err := controllers.ReceiveQuery(ctx, &params); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidTicket)
		return
	}
	out, err := c.service.Thread(ctx.Request.Context(), token, id, params.Before, params.Limit)
	respondTicket(ctx, http.StatusOK, out, err)
}

// @Summary Post a message or support reply on a ticket
// @Description The creator can send multiple messages before receiving an admin reply. Users set the status to open and admin replies set it to answered. Closed tickets must be reopened by an admin. For multiple files repeat attachments. JSON is accepted when sending text alone.
// @Tags Ticket
// @Security BearerAuth
// @Accept mpfd
// @Produce json
// @Param id path int true "Ticket ID" minimum(1)
// @Param message formData string true "Message text" maxlength(5000)
// @Param attachments formData file false "Optional PDF, PNG, or JPEG, up to five files of 10 MiB each"
// @Success 201 {object} entities.TicketMessage
// @Failure 400,401,404,409,413,503 {object} controllers.ErrorResponse
// @Router /tickets/{id}/messages [post]
func (c *TicketController) AddMessage(ctx *gin.Context) {
	token, id, ok := ticketAccess(ctx)
	if !ok {
		return
	}
	var input ticketMessageRequest
	files, closeFiles, ok := ticketInput(ctx, &input)
	defer closeFiles()
	if !ok {
		return
	}
	out, err := c.service.AddMessage(ctx.Request.Context(), token, id, input.Message, files)
	respondTicket(ctx, http.StatusCreated, out, err)
}

// @Summary Close or reopen a ticket as admin
// @Tags Ticket
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Ticket ID" minimum(1)
// @Param input body ticketStatusRequest true "Set closed or open"
// @Success 200 {object} entities.Ticket
// @Failure 400,401,404 {object} controllers.ErrorResponse
// @Router /admin/tickets/{id}/status [put]
func (c *TicketController) SetStatus(ctx *gin.Context) {
	token, id, ok := ticketAccess(ctx)
	if !ok {
		return
	}
	var input ticketStatusRequest
	if err := controllers.ReceiveJSON(ctx, &input, MaxJSONBodyBytes); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidTicket)
		return
	}
	out, err := c.service.SetStatus(ctx.Request.Context(), token, id, input.Status)
	respondTicket(ctx, http.StatusOK, out, err)
}

// @Summary Get a private download link for a ticket attachment
// @Description Available to the creator and admin. Attachment IDs are scoped to the message. Links expire after five minutes.
// @Tags Ticket
// @Security BearerAuth
// @Produce json
// @Param id path int true "Ticket ID" minimum(1)
// @Param messageId path int true "Message ID" minimum(1)
// @Param attachmentId path int true "Attachment ID within this message" minimum(1)
// @Success 200 {object} ticketDownloadResponse
// @Failure 400,401,404,503 {object} controllers.ErrorResponse
// @Router /tickets/{id}/messages/{messageId}/attachments/{attachmentId} [get]
func (c *TicketController) Attachment(ctx *gin.Context) {
	token, id, ok := ticketAccess(ctx)
	if !ok {
		return
	}
	messageID, err1 := controllers.ReceiveUintParam(ctx, "messageId", 63)
	attachmentID, err2 := controllers.ReceiveUintParam(ctx, "attachmentId", 63)
	if err1 != nil || err2 != nil || messageID == 0 || attachmentID == 0 {
		controllers.RespondError(ctx, domainerrors.ErrInvalidTicket)
		return
	}
	url, err := c.service.AttachmentURL(ctx.Request.Context(), token, id, messageID, attachmentID)
	respondTicket(ctx, http.StatusOK, ticketDownloadResponse{URL: url}, err)
}

func ticketToken(ctx *gin.Context) (string, bool) {
	ctx.Header("Cache-Control", "no-store")
	token, ok := middleware.BearerToken(ctx)
	if !ok {
		controllers.RespondError(ctx, domainerrors.ErrUnauthenticated)
	}
	return token, ok
}

func ticketAccess(ctx *gin.Context) (string, uint64, bool) {
	token, ok := ticketToken(ctx)
	if !ok {
		return "", 0, false
	}
	id, err := controllers.ReceiveUintParam(ctx, "id", 63)
	if err != nil || id == 0 {
		controllers.RespondError(ctx, domainerrors.ErrInvalidTicket)
		return "", 0, false
	}
	return token, id, true
}

func ticketInput(ctx *gin.Context, input any) ([]ports.UploadFile, func(), bool) {
	closeFiles := func() {}
	if ctx.ContentType() != "multipart/form-data" {
		if err := controllers.ReceiveJSON(ctx, input, MaxJSONBodyBytes); err != nil {
			controllers.RespondError(ctx, domainerrors.ErrInvalidTicket)
			return nil, closeFiles, false
		}
		return nil, closeFiles, true
	}

	if !ReceiveMultipart(ctx, usecase.MaxJobPostingAttachments*usecase.MaxJobPostingAttachmentBytes+MaxJSONBodyBytes) {
		return nil, closeFiles, false
	}
	form := ctx.Request.MultipartForm
	var files MultipartFiles
	closeFiles = func() {
		files.Close()
		form.RemoveAll()
	}
	if err := ctx.ShouldBindWith(input, binding.FormMultipart); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidTicket)
		return nil, closeFiles, false
	}
	for name := range form.File {
		if name != "attachments" {
			controllers.RespondError(ctx, domainerrors.ErrInvalidUpload)
			return nil, closeFiles, false
		}
	}
	attachments, err := files.OpenMany(ctx, "attachments", usecase.MaxJobPostingAttachments)
	if err != nil {
		controllers.RespondError(ctx, err)
		return nil, closeFiles, false
	}
	return attachments, closeFiles, true
}

func respondTicket(ctx *gin.Context, status int, body any, err error) {
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, status, body)
}
