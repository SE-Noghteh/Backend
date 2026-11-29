package shared

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/presentation/controllers"
)

type OpportunityQuery struct {
	Title          string                         `form:"q"`
	Sort           entities.OpportunitySort       `form:"sort"`
	Categories     []string                       `form:"category"`
	WorkModes      []string                       `form:"work_mode"`
	AgeGroups      []entities.OpportunityAgeGroup `form:"age_group"`
	Types          []entities.JobPostingType      `form:"opportunity_type"`
	SkillLevels    []entities.PostingSkillLevel   `form:"skill_level"`
	MinAmountToman *int64                         `form:"min_amount_toman"`
	MaxAmountToman *int64                         `form:"max_amount_toman"`
	Durations      []entities.OpportunityDuration `form:"duration"`
	Cities         []string                       `form:"city"`
	Limit          int                            `form:"limit,default=20" binding:"min=1,max=100"`
	Offset         int                            `form:"offset" binding:"min=0"`
}

func RespondOpportunityPage(ctx *gin.Context, page *entities.OpportunityPage, err error) {
	if err != nil {
		controllers.RespondError(ctx, err)
		return
	}
	controllers.RespondJSON(ctx, http.StatusOK, page)
}
