package general

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/presentation/controllers"
)

type CategoriesResponse struct {
	Categories []string `json:"categories"`
}

// ListCategories godoc
// @Summary List posting categories
// @Description Returns the Persian category options for work and internship postings in display order. Send the selected value as details.category.
// @Tags Categories
// @Produce json
// @Success 200 {object} CategoriesResponse
// @Router /categories [get]
func ListCategories(ctx *gin.Context) {
	controllers.RespondJSON(ctx, http.StatusOK, CategoriesResponse{
		Categories: []string{
			"طراحی و گرافیک",
			"تولید محتوا",
			"برنامه‌نویسی",
			"بازاریابی",
			"عکاسی و تدوین",
			"سایر",
		},
	})
}
