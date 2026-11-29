package routes_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/wire"
)

func TestPublicSkillsCatalog(t *testing.T) {
	router := newTestRouter(wire.GeneralControllers{}, nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/skills", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body)
	}

	var body struct {
		Skills []string `json:"skills"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Skills) != 100 {
		t.Fatalf("got %d skills, want 100", len(body.Skills))
	}
	if !slices.Equal(body.Skills, enums.Skills()) {
		t.Fatal("response must contain the full skills catalog in order")
	}
}
