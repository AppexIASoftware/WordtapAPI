package billing

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	infraRepo "github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type confirmPayPalRequest struct {
	SubscriptionID string `json:"subscription_id"`
}

type confirmPayPalCourseRequest struct {
	PayPalOrderID string `json:"paypal_order_id"`
	OrderID       string `json:"order_id"`
}

func effectiveTrialDays(plans PlansConfigDTO) int {
	if plans.TrialDays > 0 {
		return plans.TrialDays
	}
	return 7
}

// @Schema BillingSubscriptionOfferResponse {"properties":{"currency":{"type":"string"},"display_currency":{"type":"string"},"exchange_rate_pen":{"type":"number"},"paypal_enabled":{"type":"boolean"},"sub_price_pen":{"type":"number"},"sub_price_usd":{"type":"number"},"trial_days":{"type":"integer"},"trial_eligible":{"type":"boolean"}},"type":"object"}
// @Operation get /api/v1/billing/subscription/offer {"tags":["Facturación"],"summary":"Consultar billing/subscription/offer","description":"Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/billing/paypal_handlers.go:GetSubscriptionOffer`.","operationId":"get_api_v1_billing_subscription_offer","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/BillingSubscriptionOfferResponse"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}}
func (r *BillingRouter) GetSubscriptionOffer(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	if strings.TrimSpace(userID) == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	plans, _ := loadMonetizationConfigs(c.Request().Context(), r.settingRepo, false)
	usedTrial, err := r.store.HasUsedTrial(c.Request().Context(), userID)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo consultar la oferta de suscripción.", err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"sub_price_pen":     plans.SubPrice,
		"sub_price_usd":     plans.SubPriceUsd,
		"exchange_rate_pen": plans.ExchangeRatePen,
		"currency":          entities.CurrencyUSD,
		"display_currency":  entities.CurrencyPEN,
		"trial_days":        effectiveTrialDays(plans),
		"trial_eligible":    !usedTrial,
		"paypal_enabled":    r.paypalClient != nil && r.paypalClient.IsConfigured(),
	})
}

func requireSessionUser(c *echo.Context) (string, error) {
	userID, _ := c.Get("user_id").(string)
	if strings.TrimSpace(userID) == "" {
		return "", response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	return userID, nil
}

func (r *BillingRouter) requirePayPalClient(c *echo.Context) error {
	if r.paypalClient == nil || !r.paypalClient.IsConfigured() {
		return response.Fail(c, http.StatusServiceUnavailable, "PayPal no está configurado en el servidor.")
	}
	return nil
}

func (r *BillingRouter) requirePayPalContext(c *echo.Context) (string, error) {
	userID, err := requireSessionUser(c)
	if err != nil {
		return "", err
	}
	if err := r.requirePayPalClient(c); err != nil {
		return "", err
	}
	return userID, nil
}

func (r *BillingRouter) createPayPalSubscriptionCheckout(c *echo.Context, userID string) error {
	ctx := c.Request().Context()
	plans, _ := loadMonetizationConfigs(ctx, r.settingRepo, false)
	usdCents := int(math.Round(plans.SubPriceUsd * 100))
	if usdCents < 100 {
		usdCents = 100
	}
	usedTrial, err := r.store.HasUsedTrial(ctx, userID)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo verificar el estado de prueba gratuita.", err)
	}
	trialDays := 0
	if !usedTrial {
		trialDays = effectiveTrialDays(plans)
	}
	order, err := r.store.CreateSubscriptionOrder(ctx, userID, "paypal", usdCents, c.Request().Header.Get("Idempotency-Key"))
	if err != nil {
		return writeOrderError(c, err)
	}
	created, err := r.paypalClient.CreateSubscription(ctx, PayPalCreateSubscriptionInput{
		OrderID:         order.ID,
		RegularUSDCents: usdCents,
		TrialDays:       trialDays,
		ReturnURL:       "wordtap://payment/success",
		CancelURL:       "wordtap://payment/cancel",
	})
	if err != nil {
		return response.Error(c, http.StatusBadGateway, "No se pudo iniciar la suscripción en PayPal.", err)
	}
	if err := r.store.AttachOrderCheckoutID(ctx, order.ID, created.SubscriptionID); err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo vincular la orden de PayPal.", err)
	}
	out := orderResponse(order)
	out["subscription_id"] = created.SubscriptionID
	out["approval_url"] = created.ApprovalURL
	out["display_amount_pen"] = plans.SubPrice
	out["exchange_rate_pen"] = plans.ExchangeRatePen
	out["trial_days"] = trialDays
	out["trial_applied"] = trialDays > 0
	return c.JSON(http.StatusCreated, out)
}

// @Operation post /api/v1/billing/paypal/confirm {"tags":["Facturación"],"summary":"Confirmar una suscripción de PayPal","description":"Acceso: sesión Bearer requerida. Estudiante. Implementación: `internal/interface/api/rest/routes/billing/paypal_handlers.go:ConfirmPayPalSubscription`.","operationId":"post_api_v1_billing_paypal_confirm","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"confirmed":{"type":"boolean"},"status":{"type":"string"},"subscription_id":{"type":"string"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"409":{"description":"Conflicto con el estado actual.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"502":{"description":"El proveedor no respondió correctamente.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}},"requestBody":{"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"subscription_id":{"type":"string"}},"required":["subscription_id"]}}}}}
func (r *BillingRouter) ConfirmPayPalSubscription(c *echo.Context) error {
	userID, err := r.requirePayPalContext(c)
	if err != nil || userID == "" {
		return err
	}
	var req confirmPayPalRequest
	if err := c.Bind(&req); err != nil || strings.TrimSpace(req.SubscriptionID) == "" {
		return response.Fail(c, http.StatusBadRequest, "Identificador de suscripción PayPal requerido.")
	}
	subID := strings.TrimSpace(req.SubscriptionID)
	ctx := c.Request().Context()
	details, err := r.paypalClient.GetSubscription(ctx, subID)
	if err != nil {
		return response.Error(c, http.StatusBadGateway, "No se pudo verificar la suscripción con PayPal.", err)
	}
	switch details.Status {
	case "ACTIVE", "APPROVED":
	case "APPROVAL_PENDING":
		return response.Fail(c, http.StatusConflict, "La suscripción aún está pendiente de aprobación en PayPal.")
	default:
		return response.Fail(c, http.StatusBadRequest, "La suscripción en PayPal no está activa.")
	}

	usedTrial, err := r.store.HasUsedTrial(ctx, userID)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo verificar el estado de prueba gratuita.", err)
	}
	plans, _ := loadMonetizationConfigs(ctx, r.settingRepo, false)
	subStatus := "active"
	trialDays := 0
	if details.InTrial || (!usedTrial && plans.TrialDays > 0) {
		subStatus = "trialing"
		trialDays = effectiveTrialDays(plans)
	}
	err = r.store.ActivatePayPalSubscription(ctx, infraRepo.PayPalActivateParams{
		UserID:         userID,
		OrderID:        details.CustomID,
		SubscriptionID: subID,
		Status:         subStatus,
		TrialDays:      trialDays,
		PeriodEnd:      details.NextBillingTime,
	})
	if err != nil {
		return writeOrderError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"confirmed":       true,
		"subscription_id": subID,
		"status":          subStatus,
	})
}

func (r *BillingRouter) createPayPalCourseCheckout(c *echo.Context, userID, courseID string) error {
	ctx := c.Request().Context()
	order, err := r.store.CreateCourseOrder(ctx, userID, courseID, "paypal", c.Request().Header.Get("Idempotency-Key"))
	if err != nil {
		return writeOrderError(c, err)
	}
	plans, _ := loadMonetizationConfigs(ctx, r.settingRepo, false)
	usdAmount := computeUsdFromPen(float64(order.AmountCents)/100.0, plans.ExchangeRatePen)
	usdCents := int(math.Round(usdAmount * 100))
	if usdCents < 100 {
		usdCents = 100
	}
	courseTitle := "Curso WordTap"
	if order.Product != nil && strings.TrimSpace(order.Product.Name) != "" {
		courseTitle = order.Product.Name
	}
	created, err := r.paypalClient.CreateOrder(ctx, PayPalCreateOrderInput{
		OrderID:        order.ID,
		CourseTitle:    courseTitle,
		AmountUSDCents: usdCents,
		ReturnURL:      "wordtap://payment/success",
		CancelURL:      "wordtap://payment/cancel",
	})
	if err != nil {
		return response.Error(c, http.StatusBadGateway, "No se pudo iniciar el pago del curso en PayPal.", err)
	}
	if err := r.store.AttachOrderCheckoutID(ctx, order.ID, created.PayPalOrderID); err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo vincular la orden de PayPal.", err)
	}
	out := orderResponse(order)
	out["paypal_order_id"] = created.PayPalOrderID
	out["approval_url"] = created.ApprovalURL
	out["display_amount_pen"] = float64(order.AmountCents) / 100.0
	out["charge_amount_usd"] = float64(usdCents) / 100.0
	out["exchange_rate_pen"] = plans.ExchangeRatePen
	out["teacher_split_pct"] = order.TeacherSplitPct
	return c.JSON(http.StatusCreated, out)
}

// @Tags Facturación
// @Summary Confirmar el pago de un curso en PayPal
// @Description Acceso: sesión Bearer requerida. Estudiante. Implementación: `internal/interface/api/rest/routes/billing/paypal_handlers.go:ConfirmPayPalCourse`.
// @ID post_api_v1_billing_paypal_course_confirm
// @Security BearerAuth
// @RequestDTO confirmPayPalCourseRequest required
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"confirmed":{"type":"boolean"},"order_id":{"type":"string"},"paypal_order_id":{"type":"string"},"status":{"type":"string"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"409":{"description":"Conflicto con el estado actual.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"502":{"description":"El proveedor no respondió correctamente.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/billing/paypal/course/confirm [post]
func (r *BillingRouter) ConfirmPayPalCourse(c *echo.Context) error {
	userID, err := r.requirePayPalContext(c)
	if err != nil || userID == "" {
		return err
	}
	var req confirmPayPalCourseRequest
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Solicitud inválida.")
	}
	ppOrderID := firstNonEmpty(req.PayPalOrderID, req.OrderID)
	if ppOrderID == "" {
		return response.Fail(c, http.StatusBadRequest, "Identificador de orden PayPal requerido.")
	}
	ctx := c.Request().Context()
	details, err := r.paypalClient.CaptureOrder(ctx, ppOrderID)
	if err != nil {
		return response.Error(c, http.StatusBadGateway, "No se pudo capturar el pago del curso en PayPal.", err)
	}
	switch details.Status {
	case "COMPLETED":
	case "APPROVED", "CREATED", "PAYER_ACTION_REQUIRED":
		return response.Fail(c, http.StatusConflict, "El pago del curso aún está pendiente de confirmación en PayPal.")
	default:
		return response.Fail(c, http.StatusBadRequest, "El pago del curso en PayPal no fue completado.")
	}
	approved, err := r.store.ApprovePayPalCourseOrder(ctx, userID, details.ID, details.CustomID, details.CaptureID)
	if err != nil {
		return writeOrderError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"confirmed":       true,
		"order_id":        approved.ID,
		"paypal_order_id": details.ID,
		"status":          approved.Status,
	})
}

func (r *BillingRouter) handlePayPalWebhook(c *echo.Context, body []byte) error {
	if r.paypalClient == nil || !r.paypalClient.IsConfigured() {
		return response.Fail(c, http.StatusServiceUnavailable, "Webhook PayPal no configurado en el servidor.")
	}
	headers := PayPalWebhookHeaders{
		AuthAlgo:        c.Request().Header.Get("PAYPAL-AUTH-ALGO"),
		CertURL:         c.Request().Header.Get("PAYPAL-CERT-URL"),
		TransmissionID:  c.Request().Header.Get("PAYPAL-TRANSMISSION-ID"),
		TransmissionSig: c.Request().Header.Get("PAYPAL-TRANSMISSION-SIG"),
		TransmissionTS:  c.Request().Header.Get("PAYPAL-TRANSMISSION-TIME"),
	}
	verified, vErr := r.paypalClient.VerifyWebhookSignature(c.Request().Context(), headers, body)
	if vErr != nil {
		if errors.Is(vErr, ErrWebhookSecretMissing) {
			return response.Fail(c, http.StatusServiceUnavailable, "Webhook no configurado en el servidor.")
		}
		if errors.Is(vErr, ErrWebhookSignatureInvalid) {
			return response.Fail(c, http.StatusUnauthorized, "Firma de webhook PayPal inválida.")
		}
		return response.Error(c, http.StatusBadGateway, "Error verificando webhook PayPal.", vErr)
	}
	if !verified {
		return response.Fail(c, http.StatusUnauthorized, "Firma de webhook PayPal inválida.")
	}

	var evt struct {
		ID        string `json:"id"`
		EventType string `json:"event_type"`
		Resource  struct {
			ID                 string `json:"id"`
			CustomID           string `json:"custom_id"`
			BillingAgreementID string `json:"billing_agreement_id"`
			BillingInfo        struct {
				NextBillingTime string `json:"next_billing_time"`
			} `json:"billing_info"`
			PurchaseUnits []struct {
				CustomID string `json:"custom_id"`
			} `json:"purchase_units"`
			SupplementaryData struct {
				RelatedIDs struct {
					OrderID string `json:"order_id"`
				} `json:"related_ids"`
			} `json:"supplementary_data"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(body, &evt); err != nil || strings.TrimSpace(evt.ID) == "" {
		return response.Fail(c, http.StatusBadRequest, "Evento PayPal inválido.")
	}

	purchaseUnitCustomID := ""
	if len(evt.Resource.PurchaseUnits) > 0 {
		purchaseUnitCustomID = evt.Resource.PurchaseUnits[0].CustomID
	}
	relatedOrderID := strings.TrimSpace(evt.Resource.SupplementaryData.RelatedIDs.OrderID)
	if strings.EqualFold(strings.TrimSpace(evt.EventType), "CHECKOUT.ORDER.APPROVED") {
		captured, capErr := r.paypalClient.CaptureOrder(c.Request().Context(), evt.Resource.ID)
		if capErr == nil && captured != nil {
			relatedOrderID = firstNonEmpty(captured.ID, evt.Resource.ID)
			purchaseUnitCustomID = firstNonEmpty(captured.CustomID, purchaseUnitCustomID)
			if captured.CaptureID != "" {
				evt.Resource.ID = captured.CaptureID
			}
		}
	}

	syncParams, known := buildPayPalWebhookParams(
		evt.ID,
		evt.EventType,
		evt.Resource.ID,
		firstNonEmpty(evt.Resource.CustomID, purchaseUnitCustomID),
		firstNonEmpty(evt.Resource.BillingAgreementID, relatedOrderID),
		evt.Resource.BillingInfo.NextBillingTime,
		string(body),
	)
	if !known {
		return c.JSON(http.StatusOK, map[string]any{"received": true, "ignored": true})
	}
	res, err := r.store.SyncPayPalSubscriptionWebhook(c.Request().Context(), syncParams)
	if err != nil {
		if errors.Is(err, infraRepo.ErrOrderNotFound) {
			return response.Fail(c, http.StatusNotFound, "Orden de pago no encontrada.")
		}
		return response.Error(c, http.StatusInternalServerError, "Error procesando webhook PayPal.", err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"received":          true,
		"already_processed": res.AlreadyProcessed,
		"order_id":          res.OrderID,
		"status":            res.Status,
	})
}

func buildPayPalWebhookParams(eventID, eventType, resourceID, customID, agreementID, nextBillingTime, raw string) (infraRepo.PayPalWebhookSyncParams, bool) {
	out := infraRepo.PayPalWebhookSyncParams{
		ProviderEventID: strings.TrimSpace(eventID),
		EventType:       strings.TrimSpace(eventType),
		OrderID:         strings.TrimSpace(customID),
		SubscriptionID:  strings.TrimSpace(firstNonEmpty(agreementID, resourceID)),
		PaymentID:       strings.TrimSpace(resourceID),
		RawPayload:      raw,
	}
	if ts := strings.TrimSpace(nextBillingTime); ts != "" {
		if parsed, err := time.Parse(time.RFC3339, ts); err == nil {
			utc := parsed.UTC()
			out.PeriodEnd = &utc
		}
	}
	switch strings.ToUpper(strings.TrimSpace(eventType)) {
	case "BILLING.SUBSCRIPTION.ACTIVATED", "BILLING.SUBSCRIPTION.RE-ACTIVATED", "PAYMENT.SALE.COMPLETED":
		out.Status = entities.PaymentStatusApproved
		out.SubStatus = "active"
		return out, true
	case "CHECKOUT.ORDER.APPROVED", "PAYMENT.CAPTURE.COMPLETED":
		out.Status = entities.PaymentStatusApproved
		return out, true
	case "PAYMENT.CAPTURE.REFUNDED", "PAYMENT.CAPTURE.REVERSED":
		out.Status = entities.PaymentStatusRefunded
		return out, true
	case "PAYMENT.CAPTURE.DENIED":
		out.Status = entities.PaymentStatusFailed
		return out, true
	case "BILLING.SUBSCRIPTION.CANCELLED", "BILLING.SUBSCRIPTION.EXPIRED", "BILLING.SUBSCRIPTION.SUSPENDED":
		out.Status = entities.PaymentStatusCancelled
		out.SubStatus = "cancelled"
		return out, true
	case "BILLING.SUBSCRIPTION.PAYMENT.FAILED":
		out.Status = entities.PaymentStatusFailed
		out.SubStatus = "suspended"
		return out, true
	default:
		return out, false
	}
}
