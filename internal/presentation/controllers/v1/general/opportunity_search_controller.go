package general

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/application/usecase"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/presentation/controllers"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
)

type OpportunityController struct {
	service usecase.EmployerJobPostingService
}

func NewOpportunityController(service usecase.EmployerJobPostingService) *OpportunityController {
	return &OpportunityController{service: service}
}

// GetOpportunity godoc
// @Summary Get a published work or internship opportunity
// @ID getOpportunity
// @Description Returns the public posting including description, skills, work or internship terms, and signed attachment links valid for five minutes. Employer verification reflects admin approval. Expired or full postings remain readable with accepting_applications=false. Internship details include capacity, occupied seats and the delivery plan. Published_at is included when recorded.
// @Tags Opportunities
// @Produce json
// @Param id path int true "Opportunity ID from the public listing" minimum(1)
// @Success 200 {object} usecase.OpportunityDetail
// @Failure 400 {object} controllers.ErrorResponse "Invalid opportunity ID"
// @Failure 404 {object} controllers.ErrorResponse "Published opportunity not found"
// @Failure 500 {object} controllers.ErrorResponse "Internal server error"
// @Failure 503 {object} controllers.ErrorResponse "Attachment storage unavailable"
// @Header 200 {string} Cache-Control "no-store"
// @Router /opportunities/{id} [get]
func (c *OpportunityController) GetOpportunity(ctx *gin.Context) {
	id, err := controllers.ReceiveUintParam(ctx, "id", 63)
	if err != nil || id == 0 {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidOpportunityID")
		return
	}
	posting, err := c.service.GetOpportunity(ctx.Request.Context(), id)
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	controllers.RespondJSON(ctx, http.StatusOK, posting)
}

// ListOpportunities godoc
// @Summary Search published work and internship opportunities
// @ID listOpportunities
// @Description Lists published postings with an application deadline of today or later in Iran. Search matches only the title. Multiple selections within a filter match any selected value. Different filters are combined. Amounts use the work budget or the total internship stipend per intern. Older internship ads show a monthly amount. Unpaid internships have zero amount. Full internships are excluded from the list.
// @Tags Opportunities
// @Produce json
// @Param q query string false "Literal title substring" maxlength(255)
// @Param sort query string false "Sort by creation date, application deadline or amount" Enums(newest,closest_deadline,highest_amount) default(newest)
// @Param category query []string false "Exact posting category; repeat for multiple selections" collectionFormat(multi)
// @Param work_mode query []string false "Work mode" Enums(online,onsite,hybrid) collectionFormat(multi)
// @Param age_group query []string false "Age range overlaps 14–17 with parental approval or 18–23" Enums(under_18,18_to_23) collectionFormat(multi)
// @Param opportunity_type query []string false "Project or internship" Enums(work,internship) collectionFormat(multi)
// @Param skill_level query []string false "Required skill level" Enums(beginner,intermediate,advanced) collectionFormat(multi)
// @Param min_amount_toman query int false "Inclusive minimum amount in whole toman" minimum(0) format(int64)
// @Param max_amount_toman query int false "Inclusive maximum amount in whole toman" minimum(0) format(int64)
// @Param duration query []string false "Duration buckets in days: 1–2, 3–7, 8–30, over 30. An internship month counts as 30 days." Enums(under_3_days,up_to_week,up_to_month,over_month) collectionFormat(multi)
// @Param city query []string false "Employer's registered city in Persian; repeat for multiple selections" collectionFormat(multi)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param offset query int false "Number of matching results to skip" minimum(0) default(0)
// @Success 200 {object} entities.OpportunityPage
// @Failure 400 {object} controllers.ErrorResponse "Invalid query or filter values"
// @Failure 500 {object} controllers.ErrorResponse "Internal server error"
// @Router /opportunities [get]
func (c *OpportunityController) ListOpportunities(ctx *gin.Context) {
	var query shared.OpportunityQuery
	if err := controllers.ReceiveQuery(ctx, &query); err != nil {
		controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidOpportunityQuery")
		return
	}
	page, err := c.service.ListOpportunities(ctx.Request.Context(), entities.OpportunityFilters(query))
	shared.RespondOpportunityPage(ctx, page, err)
}
