package general

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/presentation/controllers"
)

type ProvincesResponse struct {
	Provinces []enums.Province `json:"provinces" swaggertype:"array,string"`
}

type CitiesResponse struct {
	Cities []enums.City `json:"cities" swaggertype:"array,string"`
}

// ListProvinces godoc
// @Summary List all provinces in Iran
// @Tags Locations
// @Produce json
// @Success 200 {object} ProvincesResponse
// @Router /provinces [get]
func ListProvinces(ctx *gin.Context) {
	controllers.RespondJSON(ctx, http.StatusOK, ProvincesResponse{Provinces: enums.Provinces()})
}

// ListCities godoc
// @Summary List cities in Iran
// @Description Pass province to list its cities. Without province, returns unique city names across Iran.
// @Tags Locations
// @Produce json
// @Param province query string false "Persian province name returned by GET /v1/provinces"
// @Success 200 {object} CitiesResponse
// @Failure 400 {object} controllers.ErrorResponse
// @Router /cities [get]
func ListCities(ctx *gin.Context) {
	province := enums.Province(ctx.Query("province"))
	cities := enums.Cities()
	if province != "" {
		if !province.Valid() {
			controllers.RespondErrorMessage(ctx, http.StatusBadRequest, "errors.invalidProvince")
			return
		}
		cities = enums.CitiesInProvince(province)
	}
	controllers.RespondJSON(ctx, http.StatusOK, CitiesResponse{Cities: cities})
}
