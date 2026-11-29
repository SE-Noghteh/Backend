package general

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/presentation/controllers"
)

type SkillsResponse struct {
	Skills []string `json:"skills"`
}

// ListSkills godoc
// @Summary List skills
// @Description Returns the full catalog of 100 Persian skill names in catalog order.
// @Tags Skills
// @Produce json
// @Success 200 {object} SkillsResponse
// @Router /skills [get]
func ListSkills(ctx *gin.Context) {
	controllers.RespondJSON(ctx, http.StatusOK, SkillsResponse{Skills: enums.Skills()})
}
