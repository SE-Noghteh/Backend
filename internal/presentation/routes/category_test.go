package routes_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"zedlancer/backend/wire"
)

func TestPublicPostingCategories(t *testing.T) {
	router := newTestRouter(wire.GeneralControllers{}, nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/categories", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("GET /v1/categories returned %d: %s", response.Code, response.Body)
	}

	var body struct {
		Categories []string `json:"categories"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := []string{"طراحی و گرافیک", "تولید محتوا", "برنامه‌نویسی", "بازاریابی", "عکاسی و تدوین", "سایر"}
	if !slices.Equal(body.Categories, want) {
		t.Fatalf("categories = %q, want %q", body.Categories, want)
	}
}
