package jobseeker

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"zedlancer/backend/internal/application/service"
	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
	"zedlancer/backend/internal/presentation/middleware"
)

type SkillPassportController struct{ service *service.SkillPassportService }

func NewSkillPassportController(service *service.SkillPassportService) *SkillPassportController {
	return &SkillPassportController{service: service}
}

type passportAboutMe struct {
	AboutMe *string `json:"about_me" binding:"required,max=5000"`
}

type passportAddProject struct {
	ContractID  uint64  `json:"contract_id" binding:"required"`
	Description *string `json:"description" binding:"required,max=5000"`
}

type passportEditProject struct {
	Description *string `json:"description" binding:"required,max=5000"`
}

type passportPersonalForm struct {
	Title       string   `form:"title" binding:"required,max=255"`
	Description *string  `form:"description" binding:"required,max=5000"`
	Skills      []string `form:"skills" binding:"max=30,dive,max=100"`
}

type passportPage struct {
	Limit  int `form:"limit,default=20" binding:"min=1,max=100"`
	Offset int `form:"offset" binding:"min=0"`
}

// @Summary Read the job seeker's About Me
// @Tags Job seekers
// @Security BearerAuth
// @Success 200 {object} passportAboutMe
// @Failure 401 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/about-me [get]
func (c *SkillPassportController) AboutMe(ctx *gin.Context) {
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	about, err := c.service.AboutMe(ctx.Request.Context(), seeker.ID)
	passportResponse(ctx, http.StatusOK, passportAboutMe{AboutMe: &about}, err)
}

// @Summary Update the job seeker's About Me
// @Tags Job seekers
// @Accept json
// @Security BearerAuth
// @Param request body passportAboutMe true "About Me text, or an empty string to clear it"
// @Success 204
// @Failure 400 {object} controllers.ErrorResponse
// @Failure 401 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/about-me [put]
func (c *SkillPassportController) UpdateAboutMe(ctx *gin.Context) {
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	var request passportAboutMe
	if !bindPassportJSON(ctx, &request) {
		return
	}
	err := c.service.SetAboutMe(ctx.Request.Context(), seeker.ID, *request.AboutMe)
	passportResponse(ctx, http.StatusNoContent, nil, err)
}

// @Summary Read activity by Jalali month
// @Description Returns the current Jalali month and the preceding 11 months in chronological order. Agreed hours are spread across the agreement dates through today in Tehran. Internships without agreed_hours use the agreement's hours_per_week.
// @Tags Job seekers
// @Security BearerAuth
// @Success 200 {object} entities.PassportActivity
// @Failure 401 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/activity [get]
func (c *SkillPassportController) Activity(ctx *gin.Context) {
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	result, err := c.service.Activity(ctx.Request.Context(), seeker.ID, time.Now())
	passportResponse(ctx, http.StatusOK, result, err)
}

// @Summary List the job seeker's skill passport evidence
// @Description Counts completed work and internship agreements containing each skill. The average uses only employer ratings and is null when no employer rating exists. Dates use the Gregorian calendar in Tehran.
// @Tags Job seekers
// @Security BearerAuth
// @Success 200 {object} passportSkillsResponse
// @Failure 401 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/skills [get]
func (c *SkillPassportController) Skills(ctx *gin.Context) {
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	skills, err := c.service.Skills(ctx.Request.Context(), seeker.ID)
	ctx.Header("Cache-Control", "no-store")
	passportResponse(ctx, http.StatusOK, passportSkillsResponse{Skills: skills}, err)
}

type passportSkillsResponse struct {
	Skills []entities.PassportSkill `json:"skills"`
}

// @Summary List completed collaborations on the job seeker's skill passport
// @Description Lists completed work and internships in descending order of start date. Dates use the Gregorian calendar in Tehran. Delivery delay is negative for early deliveries. Certificate inclusion comes from the internship terms.
// @Tags Job seekers
// @Security BearerAuth
// @Param limit query int false "Page size" default(20) minimum(1) maximum(100)
// @Param offset query int false "Page offset" default(0) minimum(0)
// @Success 200 {object} entities.PassportCollaborationPage
// @Failure 400,401 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/collaborations [get]
func (c *SkillPassportController) Collaborations(ctx *gin.Context) {
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	page, ok := bindPassportPage(ctx)
	if !ok {
		return
	}
	result, err := c.service.Collaborations(ctx.Request.Context(), seeker.ID, page.Limit, page.Offset)
	passportResponse(ctx, http.StatusOK, result, err)
}

// @Summary List reviews received from employers
// @Description Returns employer ratings and any accompanying comments on completed agreements, newest review first.
// @Tags Job seekers
// @Security BearerAuth
// @Param limit query int false "Page size" default(20) minimum(1) maximum(100)
// @Param offset query int false "Page offset" default(0) minimum(0)
// @Success 200 {object} entities.PassportEmployerReviewPage
// @Failure 400,401 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/employer-reviews [get]
func (c *SkillPassportController) EmployerReviews(ctx *gin.Context) {
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	page, ok := bindPassportPage(ctx)
	if !ok {
		return
	}
	result, err := c.service.EmployerReviews(ctx.Request.Context(), seeker.ID, page.Limit, page.Offset)
	passportResponse(ctx, http.StatusOK, result, err)
}

// @Summary List completed work or internship projects the job seeker can select
// @Tags Job seekers
// @Security BearerAuth
// @Param limit query int false "Page size" default(20) minimum(1) maximum(100)
// @Param offset query int false "Page offset" default(0) minimum(0)
// @Success 200 {array} entities.PassportProject
// @Failure 400 {object} controllers.ErrorResponse
// @Failure 401 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/projects [get]
func (c *SkillPassportController) Projects(ctx *gin.Context) {
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	page, ok := bindPassportPage(ctx)
	if !ok {
		return
	}
	projects, err := c.service.Projects(ctx.Request.Context(), seeker.ID, page.Limit, page.Offset)
	passportResponse(ctx, http.StatusOK, projects, err)
}

// @Summary Preview a completed project's final files and employer rating
// @Tags Job seekers
// @Security BearerAuth
// @Param id path int true "Contract ID"
// @Success 200 {object} entities.PassportProjectDetail
// @Failure 401 {object} controllers.ErrorResponse
// @Failure 404 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/projects/{id} [get]
func (c *SkillPassportController) ProjectPreview(ctx *gin.Context) {
	id, err := controllers.ReceiveUintParam(ctx, "id", 64)
	if err != nil || id == 0 {
		controllers.RespondError(ctx, domainerrors.ErrAgreementNotFound)
		return
	}
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	project, err := c.service.ProjectPreview(ctx.Request.Context(), seeker.ID, id)
	passportResponse(ctx, http.StatusOK, project, err)
}

// @Summary List the job seeker's portfolio items and source counts
// @Tags Job seekers
// @Security BearerAuth
// @Param limit query int false "Page size" default(20) minimum(1) maximum(100)
// @Param offset query int false "Page offset" default(0) minimum(0)
// @Success 200 {object} entities.PassportPortfolioList
// @Failure 400 {object} controllers.ErrorResponse
// @Failure 401 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/portfolio [get]
func (c *SkillPassportController) Portfolio(ctx *gin.Context) {
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	page, ok := bindPassportPage(ctx)
	if !ok {
		return
	}
	items, err := c.service.PortfolioItems(ctx.Request.Context(), seeker.ID, page.Limit, page.Offset)
	passportResponse(ctx, http.StatusOK, items, err)
}

// @Summary Add a personal portfolio item
// @Tags Job seekers
// @Accept multipart/form-data
// @Security BearerAuth
// @Param title formData string true "Title"
// @Param description formData string true "Description"
// @Param skills formData []string false "Repeat the skills field for each skill" collectionFormat(multi)
// @Param file formData file true "Personal portfolio file"
// @Success 201 {object} entities.PassportPortfolioItem
// @Failure 400 {object} controllers.ErrorResponse
// @Failure 401 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/portfolio/personal [post]
func (c *SkillPassportController) AddPersonal(ctx *gin.Context) {
	c.savePersonal(ctx, 0)
}

// @Summary Add a portfolio item from a completed platform project
// @Tags Job seekers
// @Accept json
// @Security BearerAuth
// @Param request body passportAddProject true "Selected contract and job seeker's description"
// @Success 201 {object} entities.PassportPortfolioItem
// @Failure 400 {object} controllers.ErrorResponse
// @Failure 401 {object} controllers.ErrorResponse
// @Failure 404 {object} controllers.ErrorResponse
// @Failure 409 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/portfolio/project [post]
func (c *SkillPassportController) AddProject(ctx *gin.Context) {
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	var request passportAddProject
	if !bindPassportJSON(ctx, &request) {
		return
	}
	item, err := c.service.AddProject(ctx.Request.Context(), seeker.ID, request.ContractID, *request.Description)
	passportResponse(ctx, http.StatusCreated, item, err)
}

// @Summary Replace personal portfolio fields and optionally replace the file
// @Tags Job seekers
// @Accept multipart/form-data
// @Security BearerAuth
// @Param id path int true "Portfolio item ID"
// @Param title formData string true "Title"
// @Param description formData string true "Description"
// @Param skills formData []string false "Repeat the skills field for each skill; omit to clear skills" collectionFormat(multi)
// @Param file formData file false "Replacement file"
// @Success 204
// @Failure 400 {object} controllers.ErrorResponse
// @Failure 401 {object} controllers.ErrorResponse
// @Failure 404 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/portfolio/{id} [put]
func (c *SkillPassportController) EditPersonal(ctx *gin.Context) {
	id, ok := passportItemID(ctx)
	if ok {
		c.savePersonal(ctx, id)
	}
}

// @Summary Edit the description of a portfolio item from a platform project
// @Tags Job seekers
// @Accept json
// @Security BearerAuth
// @Param id path int true "Portfolio item ID"
// @Param request body passportEditProject true "Job seeker's description"
// @Success 204
// @Failure 400 {object} controllers.ErrorResponse
// @Failure 401 {object} controllers.ErrorResponse
// @Failure 404 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/portfolio/{id}/description [patch]
func (c *SkillPassportController) EditProject(ctx *gin.Context) {
	id, ok := passportItemID(ctx)
	if !ok {
		return
	}
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	var request passportEditProject
	if !bindPassportJSON(ctx, &request) {
		return
	}
	err := c.service.EditProject(ctx.Request.Context(), seeker.ID, id, *request.Description)
	passportResponse(ctx, http.StatusNoContent, nil, err)
}

// @Summary Delete a portfolio item
// @Tags Job seekers
// @Security BearerAuth
// @Param id path int true "Portfolio item ID"
// @Success 204
// @Failure 401 {object} controllers.ErrorResponse
// @Failure 404 {object} controllers.ErrorResponse
// @Router /job-seekers/me/skill-passport/portfolio/{id} [delete]
func (c *SkillPassportController) DeletePortfolio(ctx *gin.Context) {
	id, ok := passportItemID(ctx)
	if !ok {
		return
	}
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	err := c.service.RemovePortfolioItem(ctx.Request.Context(), seeker.ID, id)
	passportResponse(ctx, http.StatusNoContent, nil, err)
}

func (c *SkillPassportController) savePersonal(ctx *gin.Context, id uint64) {
	seeker, _ := middleware.CurrentJobSeeker(ctx)
	if !shared.ReceiveMultipart(ctx, usecase.MaxJobPostingAttachmentBytes+128*1024) {
		return
	}
	defer ctx.Request.MultipartForm.RemoveAll()
	var form passportPersonalForm
	if err := ctx.ShouldBindWith(&form, binding.FormMultipart); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidPassport)
		return
	}
	var files shared.MultipartFiles
	defer files.Close()
	file, err := files.Open(ctx, "file", id == 0)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	item, err := c.service.SavePersonal(ctx.Request.Context(), seeker.ID, id, form.Title, *form.Description, form.Skills, file)
	status := http.StatusCreated
	if id != 0 {
		status = http.StatusNoContent
	}
	passportResponse(ctx, status, item, err)
}

func passportItemID(ctx *gin.Context) (uint64, bool) {
	id, err := controllers.ReceiveUintParam(ctx, "id", 64)
	if err != nil || id == 0 {
		controllers.RespondError(ctx, domainerrors.ErrPortfolioNotFound)
		return 0, false
	}
	return id, true
}

func bindPassportJSON(ctx *gin.Context, request any) bool {
	if err := controllers.ReceiveJSON(ctx, request, 64*1024); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidPassport)
		return false
	}
	return true
}

func bindPassportPage(ctx *gin.Context) (passportPage, bool) {
	var page passportPage
	if err := controllers.ReceiveQuery(ctx, &page); err != nil {
		controllers.RespondError(ctx, domainerrors.ErrInvalidPassport)
		return page, false
	}
	return page, true
}

func passportResponse(ctx *gin.Context, status int, data any, err error) {
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	if status == http.StatusNoContent {
		controllers.RespondNoContent(ctx)
		return
	}
	controllers.RespondJSON(ctx, status, data)
}
