package payment

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWorkGatewayCheckoutAndVerification(t *testing.T) {
	expires := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-adapter-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/payments":
			var payment struct {
				ID      string    `json:"payment_id"`
				Amount  int64     `json:"amount_toman"`
				Expires time.Time `json:"expires_at"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payment); err != nil || payment.ID != "attempt" || payment.Amount != 2500 || !payment.Expires.Equal(expires) {
				http.Error(w, "invalid checkout", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"payment_url":"https://checkout.example/attempt"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/payments/attempt":
			_, _ = w.Write([]byte(`{"status":"paid","amount_toman":2500,"reference":"unique-ref","paid_at":"2027-12-20T12:00:00Z"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	gateway := WorkGateway{baseURL: server.URL, token: "test-adapter-token", client: server.Client()}
	checkout, err := gateway.Create(t.Context(), "attempt", 2500, expires)
	if err != nil || checkout != "https://checkout.example/attempt" {
		t.Fatalf("checkout: %q, %v", checkout, err)
	}
	verified, err := gateway.Verify(t.Context(), "attempt")
	if err != nil || verified.Status != "paid" || verified.Reference != "unique-ref" || verified.AmountToman != 2500 || verified.PaidAt.IsZero() {
		t.Fatalf("verification: %+v, %v", verified, err)
	}
}
