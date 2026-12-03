package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"zedlancer/backend/bootstrap"
	"zedlancer/backend/internal/domain/ports"
)

type WorkGateway struct {
	baseURL, token string
	simulation     bool
	client         *http.Client
}

func NewWorkGateway() *WorkGateway {
	settings := bootstrap.Run().Env.WorkPayment
	return &WorkGateway{
		baseURL:    strings.TrimRight(settings.URL, "/"),
		token:      settings.Token,
		simulation: settings.Simulation && strings.TrimSpace(settings.URL) == "" && strings.TrimSpace(settings.Token) == "",
		client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

func (g *WorkGateway) SimulationEnabled() bool { return g.simulation }

func (g *WorkGateway) Create(ctx context.Context, id string, amount int64, expiresAt time.Time) (string, error) {
	var response struct {
		PaymentURL string `json:"payment_url"`
	}
	if err := g.request(ctx, http.MethodPost, "/payments", map[string]any{"payment_id": id, "amount_toman": amount, "expires_at": expiresAt}, &response); err != nil {
		return "", err
	}
	parsed, err := url.Parse(response.PaymentURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return "", errors.New("invalid checkout URL")
	}
	return response.PaymentURL, nil
}

func (g *WorkGateway) Verify(ctx context.Context, id string) (ports.VerifiedWorkPayment, error) {
	var response ports.VerifiedWorkPayment
	err := g.request(ctx, http.MethodGet, "/payments/"+url.PathEscape(id), nil, &response)
	return response, err
}

func (g *WorkGateway) request(ctx context.Context, method, path string, input, output any) error {
	base, err := url.Parse(g.baseURL)
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || g.token == "" {
		return errors.New("work payment gateway is not configured")
	}
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.baseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("work payment gateway request failed")
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32*1024)).Decode(output)
}
