package billing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

func (c *HTTPPayPalClient) CreateOrder(ctx context.Context, input PayPalCreateOrderInput) (*PayPalCreatedOrder, error) {
	if input.AmountUSDCents < 100 {
		return nil, errors.New("paypal order amount must be at least 1.00 USD")
	}
	token, err := c.requireToken(ctx)
	if err != nil {
		return nil, err
	}
	desc := strings.TrimSpace(input.CourseTitle)
	if desc == "" {
		desc = "Curso WordTap"
	}
	if len([]rune(desc)) > 120 {
		desc = string([]rune(desc)[:120])
	}

	payload := map[string]any{
		"intent": "CAPTURE",
		"purchase_units": []map[string]any{
			{
				"reference_id": input.OrderID,
				"custom_id":    input.OrderID,
				"description":  desc,
				"amount": map[string]any{
					"currency_code": "USD",
					"value":         fmt.Sprintf("%.2f", float64(input.AmountUSDCents)/100.0),
				},
			},
		},
		"application_context": payPalApplicationContext("PAY_NOW", input.ReturnURL, input.CancelURL),
	}
	var res struct {
		ID    string       `json:"id"`
		Links []payPalLink `json:"links"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v2/checkout/orders", token, payload, &res); err != nil {
		return nil, err
	}
	approvalURL := findPayPalApprovalURL(res.Links)
	if res.ID == "" || approvalURL == "" {
		return nil, errors.New("paypal order approval link missing")
	}
	return &PayPalCreatedOrder{
		PayPalOrderID: res.ID,
		ApprovalURL:   approvalURL,
	}, nil
}

func (c *HTTPPayPalClient) CaptureOrder(ctx context.Context, paypalOrderID string) (*PayPalOrderDetails, error) {
	token, err := c.requireToken(ctx)
	if err != nil {
		return nil, err
	}
	var raw payPalOrderResponse
	oid := strings.TrimSpace(paypalOrderID)
	err = c.doJSON(ctx, http.MethodPost, "/v2/checkout/orders/"+oid+"/capture", token, map[string]any{}, &raw)
	if err != nil {
		var apiErr *payPalAPIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusUnprocessableEntity && strings.Contains(apiErr.Body, "ORDER_ALREADY_CAPTURED") {
			return c.GetOrder(ctx, oid)
		}
		return nil, err
	}
	return raw.toDetails(), nil
}

func (c *HTTPPayPalClient) GetOrder(ctx context.Context, paypalOrderID string) (*PayPalOrderDetails, error) {
	token, err := c.requireToken(ctx)
	if err != nil {
		return nil, err
	}
	var raw payPalOrderResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v2/checkout/orders/"+strings.TrimSpace(paypalOrderID), token, nil, &raw); err != nil {
		return nil, err
	}
	return raw.toDetails(), nil
}

type payPalOrderResponse struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	PurchaseUnits []struct {
		CustomID string `json:"custom_id"`
		Payments struct {
			Captures []struct {
				ID string `json:"id"`
			} `json:"captures"`
		} `json:"payments"`
	} `json:"purchase_units"`
}

func (r *payPalOrderResponse) toDetails() *PayPalOrderDetails {
	out := &PayPalOrderDetails{
		ID:     strings.TrimSpace(r.ID),
		Status: strings.ToUpper(strings.TrimSpace(r.Status)),
	}
	if len(r.PurchaseUnits) > 0 {
		out.CustomID = strings.TrimSpace(r.PurchaseUnits[0].CustomID)
		if len(r.PurchaseUnits[0].Payments.Captures) > 0 {
			out.CaptureID = strings.TrimSpace(r.PurchaseUnits[0].Payments.Captures[0].ID)
		}
	}
	return out
}
