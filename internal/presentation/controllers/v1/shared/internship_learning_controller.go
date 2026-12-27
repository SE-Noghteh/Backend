package shared

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/exceptions"
	"zedlancer/backend/internal/presentation/controllers"
)

type internshipDownload struct {
	URL string `json:"url"`
}

// @Summary Read your internship course content
// @Description The employer can view the chapters, lessons, media metadata and announcements immediately after posting.
// @Tags Internship learning
// @Security BearerAuth
// @Produce json
// @Param id path int true "Internship posting ID" minimum(1)
// @Success 200 {object} entities.InternshipLearning
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /employer/internship-postings/{id}/learning [get]
func (c *WorkAgreementController) EmployerInternshipLearning(ctx *gin.Context) {
	c.internshipLearning(ctx, enums.RoleIndividualEmployer)
}

// @Summary Read the course content for your internship
// @Description Once the course starts, an enrolled intern can access all course material and their own read history.
// @Tags Internship learning
// @Security BearerAuth
// @Produce json
// @Param id path int true "Internship contract ID" minimum(1)
// @Success 200 {object} entities.InternshipLearning
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /job-seekers/internships/{id}/learning [get]
func (c *WorkAgreementController) SeekerInternshipLearning(ctx *gin.Context) {
	c.internshipLearning(ctx, enums.RoleJobSeeker)
}

func (c *WorkAgreementController) internshipLearning(ctx *gin.Context, role enums.AccountRole) {
	token, id, ok := agreementAccess(ctx)
	if ok {
		content, err := c.service.ReadInternshipLearning(ctx.Request.Context(), token, role, id)
		respondJobApplication(ctx, http.StatusOK, content, err)
	}
}

// @Summary Save chapters, lessons and announcements for an internship course
// @Description Send the whole curriculum with its latest revision. Array order controls display order. Move a lesson by changing chapter_id or clearing it for the general section. Removing a lesson deletes its attachments and retires its ID. To delete a chapter and keep its lessons, move those lessons in the same request. Existing lesson IDs keep their attachments. Send resource files separately.
// @Tags Internship learning
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path int true "Internship posting ID" minimum(1)
// @Param request body entities.InternshipLearningInput true "Chapters, lessons and announcements in display order"
// @Success 200 {object} entities.InternshipLearning
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /employer/internship-postings/{id}/learning [put]
func (c *WorkAgreementController) SaveInternshipLearning(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	var input entities.InternshipLearningInput
	if err := controllers.ReceiveJSON(ctx, &input, 2*1024*1024); err != nil {
		controllers.RespondError(ctx, exceptions.NewBindingError(err))
		return
	}
	content, err := c.service.SaveInternshipLearning(ctx.Request.Context(), token, id, input)
	respondJobApplication(ctx, http.StatusOK, content, err)
}

// @Summary Attach a learning resource to an internship lesson
// @Description Upload one file per request. A lesson can contain multiple MP4, MOV, WebM, PDF, DOCX, PPTX, XLSX, PNG, JPEG or VTT files. Limits are 100 MiB for video, 2 MiB for subtitles and 25 MiB for other files.
// @Tags Internship learning
// @Security BearerAuth
// @Accept mpfd
// @Produce json
// @Param id path int true "Internship posting ID" minimum(1)
// @Param lessonId path string true "Stable lesson ID"
// @Param file formData file true "Course resource"
// @Param caption formData string false "Optional resource caption"
// @Success 201 {object} entities.InternshipResource
// @Failure 400,401,404,413,500,503 {object} controllers.ErrorResponse
// @Router /employer/internship-postings/{id}/learning/lessons/{lessonId}/resources [post]
func (c *WorkAgreementController) UploadInternshipResource(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok || !ReceiveMultipart(ctx, 101*1024*1024) {
		return
	}
	form := ctx.Request.MultipartForm
	defer form.RemoveAll()
	if len(form.File) != 1 || len(form.Value) != len(form.Value["caption"]) || len(form.Value["caption"]) > 1 {
		controllers.RespondError(ctx, domainerrors.ErrInvalidUpload)
		return
	}
	var files MultipartFiles
	defer files.Close()
	file, err := files.Open(ctx, "file", true)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	resource, err := c.service.UploadInternshipResource(ctx.Request.Context(), token, id, ctx.Param("lessonId"), ctx.PostForm("caption"), *file)
	respondJobApplication(ctx, http.StatusCreated, resource, err)
}

// @Summary Get a private download URL for your course resource
// @Tags Internship learning
// @Security BearerAuth
// @Produce json
// @Param id path int true "Internship posting ID" minimum(1)
// @Param resourceId path int true "Resource ID" minimum(1)
// @Success 200 {object} internshipDownload
// @Failure 400,401,404,500,503 {object} controllers.ErrorResponse
// @Router /employer/internship-postings/{id}/learning/resources/{resourceId} [get]
func (c *WorkAgreementController) EmployerInternshipResource(ctx *gin.Context) {
	c.internshipResource(ctx, enums.RoleIndividualEmployer)
}

// @Summary Get a private download URL for an enrolled course resource
// @Description The URL expires after five minutes. Request a new URL when it expires.
// @Tags Internship learning
// @Security BearerAuth
// @Produce json
// @Param id path int true "Internship contract ID" minimum(1)
// @Param resourceId path int true "Resource ID" minimum(1)
// @Success 200 {object} internshipDownload
// @Failure 400,401,404,409,500,503 {object} controllers.ErrorResponse
// @Router /job-seekers/internships/{id}/learning/resources/{resourceId} [get]
func (c *WorkAgreementController) SeekerInternshipResource(ctx *gin.Context) {
	c.internshipResource(ctx, enums.RoleJobSeeker)
}

func (c *WorkAgreementController) internshipResource(ctx *gin.Context, role enums.AccountRole) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	resource, ok := workflowTarget(ctx, "resourceId")
	if !ok {
		return
	}
	url, err := c.service.InternshipResourceURL(ctx.Request.Context(), token, role, id, resource)
	respondJobApplication(ctx, http.StatusOK, internshipDownload{URL: url}, err)
}

// @Summary Remove a learning resource from your course
// @Tags Internship learning
// @Security BearerAuth
// @Param id path int true "Internship posting ID" minimum(1)
// @Param resourceId path int true "Resource ID" minimum(1)
// @Success 204
// @Failure 400,401,404,500 {object} controllers.ErrorResponse
// @Router /employer/internship-postings/{id}/learning/resources/{resourceId} [delete]
func (c *WorkAgreementController) DeleteInternshipResource(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if !ok {
		return
	}
	resource, ok := workflowTarget(ctx, "resourceId")
	if !ok {
		return
	}
	if err := c.service.DeleteInternshipResource(ctx.Request.Context(), token, id, resource); err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

// @Summary Mark a lesson read for your internship contract
// @Tags Internship learning
// @Security BearerAuth
// @Produce json
// @Param id path int true "Internship contract ID" minimum(1)
// @Param lessonId path string true "Lesson ID"
// @Success 200 {object} entities.InternshipLesson
// @Failure 400,401,404,409,500 {object} controllers.ErrorResponse
// @Router /job-seekers/internships/{id}/learning/lessons/{lessonId}/read [put]
func (c *WorkAgreementController) ReadInternshipLesson(ctx *gin.Context) {
	token, id, ok := agreementAccess(ctx)
	if ok {
		lesson, err := c.service.ReadInternshipLesson(ctx.Request.Context(), token, id, ctx.Param("lessonId"))
		respondJobApplication(ctx, http.StatusOK, lesson, err)
	}
}
