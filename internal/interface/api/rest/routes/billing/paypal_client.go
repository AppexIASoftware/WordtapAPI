package billing

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type PayPalCreateSubscriptionInput struct {
	OrderID         string
	RegularUSDCents int
	TrialDays       int
	ReturnURL       string
	CancelURL       string
}

type PayPalCreatedSubscription struct {
	SubscriptionID string
	ApprovalURL    string
	PlanID         string
}

type PayPalSubscriptionDetails struct {
	ID              string
	Status          string
	CustomID        string
	InTrial         bool
	NextBillingTime *time.Time
}

type PayPalWebhookHeaders struct {
	AuthAlgo        string
	CertURL         string
	TransmissionID  string
	TransmissionSig string
	TransmissionTS  string
}

type PayPalCreateOrderInput struct {
	OrderID        string
	CourseTitle    string
	AmountUSDCents int
	ReturnURL      string
	CancelURL      string
}

type PayPalCreatedOrder struct {
	PayPalOrderID string
	ApprovalURL   string
}

type PayPalOrderDetails struct {
	ID        string
	Status    string
	CustomID  string
	CaptureID string
}

type PayPalClient interface {
	IsConfigured() bool
	CreateSubscription(ctx context.Context, input PayPalCreateSubscriptionInput) (*PayPalCreatedSubscription, error)
	GetSubscription(ctx context.Context, subscriptionID string) (*PayPalSubscriptionDetails, error)
	CreateOrder(ctx context.Context, input PayPalCreateOrderInput) (*PayPalCreatedOrder, error)
	CaptureOrder(ctx context.Context, paypalOrderID string) (*PayPalOrderDetails, error)
	GetOrder(ctx context.Context, paypalOrderID string) (*PayPalOrderDetails, error)
	VerifyWebhookSignature(ctx context.Context, headers PayPalWebhookHeaders, rawBody []byte) (bool, error)
}

type HTTPPayPalClient struct {
	baseURL      string
	clientID     string
	clientSecret string
	webhookID    string
	httpClient   *http.Client

	mu          sync.Mutex
	accessToken string
	tokenExpiry time.Time
	productID   string
	planCache   map[string]string
}

func NewHTTPPayPalClientFromEnv() *HTTPPayPalClient {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("PAYPAL_ENV")))
	base := "https://api-m.sandbox.paypal.com"
	if env == "live" || env == "production" {
		base = "https://api-m.paypal.com"
	}
	return &HTTPPayPalClient{
		baseURL:      base,
		clientID:     strings.TrimSpace(os.Getenv("PAYPAL_CLIENT_ID")),
		clientSecret: strings.TrimSpace(os.Getenv("PAYPAL_CLIENT_SECRET")),
		webhookID:    strings.TrimSpace(os.Getenv("PAYPAL_WEBHOOK_ID")),
		productID:    strings.TrimSpace(os.Getenv("PAYPAL_PRODUCT_ID")),
		httpClient:   &http.Client{Timeout: 15 * time.Second},
		planCache:    make(map[string]string),
	}
}

func (c *HTTPPayPalClient) IsConfigured() bool {
	return c != nil && c.clientID != "" && c.clientSecret != ""
}

type payPalLink struct {
	Href string `json:"href"`
	Rel  string `json:"rel"`
}

func (c *HTTPPayPalClient) requireToken(ctx context.Context) (string, error) {
	if !c.IsConfigured() {
		return "", errors.New("paypal credentials not configured")
	}
	return c.getAccessToken(ctx)
}

func payPalApplicationContext(userAction, returnURL, cancelURL string) map[string]any {
	ret := strings.TrimSpace(returnURL)
	if ret == "" {
		ret = "wordtap://payment/success"
	}
	can := strings.TrimSpace(cancelURL)
	if can == "" {
		can = "wordtap://payment/cancel"
	}
	return map[string]any{
		"brand_name":          "WordTap",
		"locale":              "es-PE",
		"shipping_preference": "NO_SHIPPING",
		"user_action":         userAction,
		"return_url":          ret,
		"cancel_url":          can,
	}
}

func findPayPalApprovalURL(links []payPalLink) string {
	for _, l := range links {
		if l.Rel == "approve" || l.Rel == "payer-action" {
			return l.Href
		}
	}
	return ""
}

func (c *HTTPPayPalClient) CreateSubscription(ctx context.Context, input PayPalCreateSubscriptionInput) (*PayPalCreatedSubscription, error) {
	token, err := c.requireToken(ctx)
	if err != nil {
		return nil, err
	}
	planID, err := c.ensurePlanID(ctx, token, input.RegularUSDCents, input.TrialDays)
	if err != nil {
		return nil, err
	}

	payload := map[string]any{
		"plan_id":             planID,
		"custom_id":           input.OrderID,
		"application_context": payPalApplicationContext("SUBSCRIBE_NOW", input.ReturnURL, input.CancelURL),
	}
	var res struct {
		ID    string       `json:"id"`
		Links []payPalLink `json:"links"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/billing/subscriptions", token, payload, &res); err != nil {
		return nil, err
	}
	approvalURL := findPayPalApprovalURL(res.Links)
	if res.ID == "" || approvalURL == "" {
		return nil, errors.New("paypal subscription approval link missing")
	}
	return &PayPalCreatedSubscription{
		SubscriptionID: res.ID,
		ApprovalURL:    approvalURL,
		PlanID:         planID,
	}, nil
}

func (c *HTTPPayPalClient) GetSubscription(ctx context.Context, subscriptionID string) (*PayPalSubscriptionDetails, error) {
	if !c.IsConfigured() {
		return nil, errors.New("paypal credentials not configured")
	}
	token, err := c.getAccessToken(ctx)
	if err != nil {
		return nil, err
	}
	var res struct {
		ID          string `json:"id"`
		Status      string `json:"status"`
		CustomID    string `json:"custom_id"`
		BillingInfo struct {
			NextBillingTime string `json:"next_billing_time"`
			LastPayment     *struct {
				Amount struct {
					Value string `json:"value"`
				} `json:"amount"`
			} `json:"last_payment"`
			CycleExecutions []struct {
				TenureType      string `json:"tenure_type"`
				CyclesCompleted int    `json:"cycles_completed"`
				CyclesRemaining int    `json:"cycles_remaining"`
			} `json:"cycle_executions"`
		} `json:"billing_info"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/billing/subscriptions/"+strings.TrimSpace(subscriptionID), token, nil, &res); err != nil {
		return nil, err
	}
	hasTrialCycle := false
	regularCompleted := 0
	for _, cy := range res.BillingInfo.CycleExecutions {
		switch strings.ToUpper(strings.TrimSpace(cy.TenureType)) {
		case "TRIAL":
			if cy.CyclesCompleted > 0 || cy.CyclesRemaining > 0 {
				hasTrialCycle = true
			}
		case "REGULAR":
			regularCompleted += cy.CyclesCompleted
		}
	}
	lastPaidPositive := false
	if res.BillingInfo.LastPayment != nil {
		if v, pErr := strconv.ParseFloat(strings.TrimSpace(res.BillingInfo.LastPayment.Amount.Value), 64); pErr == nil && v > 0 {
			lastPaidPositive = true
		}
	}
	out := &PayPalSubscriptionDetails{
		ID:       res.ID,
		Status:   strings.ToUpper(strings.TrimSpace(res.Status)),
		CustomID: strings.TrimSpace(res.CustomID),
		InTrial:  hasTrialCycle && regularCompleted == 0 && !lastPaidPositive,
	}
	if ts := strings.TrimSpace(res.BillingInfo.NextBillingTime); ts != "" {
		if parsed, pErr := time.Parse(time.RFC3339, ts); pErr == nil {
			utc := parsed.UTC()
			out.NextBillingTime = &utc
		}
	}
	return out, nil
}

func (c *HTTPPayPalClient) VerifyWebhookSignature(ctx context.Context, headers PayPalWebhookHeaders, rawBody []byte) (bool, error) {
	if !c.IsConfigured() || c.webhookID == "" {
		return false, ErrWebhookSecretMissing
	}
	if strings.TrimSpace(headers.TransmissionID) == "" || strings.TrimSpace(headers.TransmissionSig) == "" {
		return false, ErrWebhookSignatureInvalid
	}
	token, err := c.getAccessToken(ctx)
	if err != nil {
		return false, err
	}
	payload := map[string]any{
		"auth_algo":         headers.AuthAlgo,
		"cert_url":          headers.CertURL,
		"transmission_id":   headers.TransmissionID,
		"transmission_sig":  headers.TransmissionSig,
		"transmission_time": headers.TransmissionTS,
		"webhook_id":        c.webhookID,
		"webhook_event":     json.RawMessage(rawBody),
	}
	var res struct {
		VerificationStatus string `json:"verification_status"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/notifications/verify-webhook-signature", token, payload, &res); err != nil {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(res.VerificationStatus), "SUCCESS"), nil
}

func (c *HTTPPayPalClient) getAccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.accessToken != "" && time.Now().UTC().Before(c.tokenExpiry) {
		tok := c.accessToken
		c.mu.Unlock()
		return tok, nil
	}
	c.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/oauth2/token", strings.NewReader("grant_type=client_credentials"))
	if err != nil {
		return "", err
	}
	creds := base64.StdEncoding.EncodeToString([]byte(c.clientID + ":" + c.clientSecret))
	req.Header.Set("Authorization", "Basic "+creds)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("paypal auth status %d", resp.StatusCode)
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.AccessToken == "" {
		return "", errors.New("invalid paypal token response")
	}
	ttl := time.Duration(out.ExpiresIn-60) * time.Second
	if ttl < time.Minute {
		ttl = time.Minute
	}
	c.mu.Lock()
	c.accessToken = out.AccessToken
	c.tokenExpiry = time.Now().UTC().Add(ttl)
	c.mu.Unlock()
	return out.AccessToken, nil
}

func (c *HTTPPayPalClient) ensureProductID(ctx context.Context, token string) (string, error) {
	c.mu.Lock()
	existing := c.productID
	c.mu.Unlock()
	if existing != "" {
		return existing, nil
	}
	var res struct {
		ID string `json:"id"`
	}
	payload := map[string]any{
		"name":        "WordTap Pro",
		"description": "Suscripción mensual WordTap Pro",
		"type":        "SERVICE",
		"category":    "EDUCATIONAL_AND_TEXTBOOKS",
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/catalogs/products", token, payload, &res); err != nil {
		return "", err
	}
	if res.ID == "" {
		return "", errors.New("paypal product id missing")
	}
	c.mu.Lock()
	c.productID = res.ID
	c.mu.Unlock()
	return res.ID, nil
}

func (c *HTTPPayPalClient) ensurePlanID(ctx context.Context, token string, regularUSDCents, trialDays int) (string, error) {
	cacheKey := fmt.Sprintf("%d:%d", regularUSDCents, trialDays)
	c.mu.Lock()
	if id, ok := c.planCache[cacheKey]; ok && id != "" {
		c.mu.Unlock()
		return id, nil
	}
	c.mu.Unlock()

	prodID, err := c.ensureProductID(ctx, token)
	if err != nil {
		return "", err
	}

	cycles := make([]map[string]any, 0, 2)
	seq := 1
	if trialDays > 0 {
		cycles = append(cycles, map[string]any{
			"frequency":    map[string]any{"interval_unit": "DAY", "interval_count": trialDays},
			"tenure_type":  "TRIAL",
			"sequence":     seq,
			"total_cycles": 1,
			"pricing_scheme": map[string]any{
				"fixed_price": map[string]any{"value": "0.00", "currency_code": "USD"},
			},
		})
		seq++
	}
	cycles = append(cycles, map[string]any{
		"frequency":    map[string]any{"interval_unit": "MONTH", "interval_count": 1},
		"tenure_type":  "REGULAR",
		"sequence":     seq,
		"total_cycles": 0,
		"pricing_scheme": map[string]any{
			"fixed_price": map[string]any{
				"value":         fmt.Sprintf("%.2f", float64(regularUSDCents)/100.0),
				"currency_code": "USD",
			},
		},
	})

	payload := map[string]any{
		"product_id":     prodID,
		"name":           fmt.Sprintf("WordTap Pro $%.2f/mes", float64(regularUSDCents)/100.0),
		"description":    "Acceso completo a WordTap Pro",
		"status":         "ACTIVE",
		"billing_cycles": cycles,
		"payment_preferences": map[string]any{
			"auto_bill_outstanding":     true,
			"payment_failure_threshold": 2,
		},
	}
	var res struct {
		ID string `json:"id"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/billing/plans", token, payload, &res); err != nil {
		return "", err
	}
	if res.ID == "" {
		return "", errors.New("paypal plan id missing")
	}
	c.mu.Lock()
	c.planCache[cacheKey] = res.ID
	c.mu.Unlock()
	return res.ID, nil
}

func (c *HTTPPayPalClient) doJSON(ctx context.Context, method, path, token string, body any, dst any) error {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &payPalAPIError{Path: path, StatusCode: resp.StatusCode, Body: string(respBytes)}
	}
	if dst != nil && len(respBytes) > 0 {
		return json.Unmarshal(respBytes, dst)
	}
	return nil
}

type payPalAPIError struct {
	Path       string
	StatusCode int
	Body       string
}

func (e *payPalAPIError) Error() string {
	return fmt.Sprintf("paypal api %s status %d", e.Path, e.StatusCode)
}
