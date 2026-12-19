package billing

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	infraRepo "github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

const maxWebhookBodyBytes = 256 * 1024

var (
	ErrWebhookSecretMissing    = errors.New("webhook secret is not configured")
	ErrWebhookSignatureInvalid = errors.New("invalid webhook signature")
)

type BillingStore interface {
	CreateCourseOrder(ctx context.Context, userID, courseID, provider, idempotencyKey string) (*entities.Order, error)
	CreateSubscriptionOrder(ctx context.Context, userID, provider string, priceCents int, idempotencyKey string) (*entities.Order, error)
	ListStudentEntitlements(ctx context.Context, userID string) (*infraRepo.StudentEntitlementSummary, error)
	HasUsedTrial(ctx context.Context, userID string) (bool, error)
	AttachOrderCheckoutID(ctx context.Context, orderID, checkoutID string) error
	ActivatePayPalSubscription(ctx context.Context, params infraRepo.PayPalActivateParams) error
	ApprovePayPalCourseOrder(ctx context.Context, userID, paypalOrderID, customOrderID, captureID string) (*entities.Order, error)
	SyncPayPalSubscriptionWebhook(ctx context.Context, params infraRepo.PayPalWebhookSyncParams) (*infraRepo.WebhookProcessResult, error)
}

type BillingRouter struct {
	store        BillingStore
	settingRepo  domainRepo.PlatformSettingRepository
	paypalClient PayPalClient
}

func NewBillingRouter(store BillingStore, settingRepo domainRepo.PlatformSettingRepository) *BillingRouter {
	return &BillingRouter{
		store:       store,
		settingRepo: settingRepo,
	}
}

func (r *BillingRouter) WithPayPalClient(client PayPalClient) *BillingRouter {
	r.paypalClient = client
	return r
}

func (r *BillingRouter) RegisterRoutes(
	v1 *echo.Group,
	authMiddleware echo.MiddlewareFunc,
	studentOnly echo.MiddlewareFunc,
	webhookLimiter echo.MiddlewareFunc,
) {
	group := v1.Group("/billing")
	group.Use(authMiddleware)
	group.GET("/entitlements/me", r.GetMyEntitlements)
	group.GET("/subscription/offer", r.GetSubscriptionOffer)
	group.POST("/checkout/course/:courseId", r.CreateCourseCheckout, studentOnly)
	group.POST("/checkout/subscription", r.CreateSubscriptionCheckout, studentOnly)
	group.POST("/paypal/confirm", r.ConfirmPayPalSubscription, studentOnly)
	group.POST("/paypal/course/confirm", r.ConfirmPayPalCourse, studentOnly)

	wh := v1.Group("/webhooks/payments")
	if webhookLimiter != nil {
		wh.POST("/:provider", r.HandleWebhook, webhookLimiter)
	} else {
		wh.POST("/:provider", r.HandleWebhook)
	}
}

type checkoutRequest struct {
	Provider string `json:"provider"`
}

// @Schema PostBillingCheckoutCourseByCourseIdResponse {"type":"object","properties":{"order_id":{"type":"string"},"product_id":{"type":"string"},"provider":{"type":"string"},"currency":{"type":"string"},"status":{"type":"string"},"approval_url":{"type":"string"},"amount_cents":{"type":"integer"},"display_amount_pen":{"type":"number"},"exchange_rate_pen":{"type":"number"},"paypal_order_id":{"type":"string"},"charge_amount_usd":{"type":"number"},"teacher_split_pct":{"type":"number"}}}
// @Tags Facturación
// @Summary Crear billing/checkout/course/{courseId}
// @Description Acceso: sesión Bearer requerida. Estudiante. Implementación: `internal/interface/api/rest/routes/billing/billing_router.go:CreateCourseCheckout`.
// @ID post_api_v1_billing_checkout_course_courseId
// @Security BearerAuth
// @Params [{"name":"courseId","in":"path","required":true,"schema":{"type":"string"}},{"name":"Idempotency-Key","in":"header","schema":{"type":"string"},"description":"Identificador de idempotencia de la solicitud."}]
// @Responses {"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostBillingCheckoutCourseByCourseIdResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"502":{"description":"El proveedor no respondió correctamente.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/billing/checkout/course/{courseId} [post]
func (r *BillingRouter) CreateCourseCheckout(c *echo.Context) error {
	userID, err := requireSessionUser(c)
	if err != nil {
		return err
	}
	courseID := strings.TrimSpace(c.Param("courseId"))
	if courseID == "" {
		return response.Fail(c, http.StatusBadRequest, "Curso o sesión inválida.")
	}
	if _, ok := parseCheckoutProvider(c); !ok {
		return response.Fail(c, http.StatusBadRequest, "Solo se admite PayPal como pasarela de pago.")
	}
	if err := r.requirePayPalClient(c); err != nil {
		return err
	}
	return r.createPayPalCourseCheckout(c, userID, courseID)
}

// @Schema PostBillingCheckoutSubscriptionResponse {"type":"object","properties":{"order_id":{"type":"string"},"product_id":{"type":"string"},"provider":{"type":"string"},"currency":{"type":"string"},"status":{"type":"string"},"approval_url":{"type":"string"},"amount_cents":{"type":"integer"},"display_amount_pen":{"type":"number"},"exchange_rate_pen":{"type":"number"},"subscription_id":{"type":"string"},"trial_days":{"type":"integer"},"trial_applied":{"type":"boolean"}}}
// @Tags Facturación
// @Summary Crear billing/checkout/subscription
// @Description Acceso: sesión Bearer requerida. Estudiante. Implementación: `internal/interface/api/rest/routes/billing/billing_router.go:CreateSubscriptionCheckout`.
// @ID post_api_v1_billing_checkout_subscription
// @Security BearerAuth
// @Params [{"name":"Idempotency-Key","in":"header","schema":{"type":"string"},"description":"Identificador de idempotencia de la solicitud."}]
// @Responses {"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostBillingCheckoutSubscriptionResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"502":{"description":"El proveedor no respondió correctamente.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/billing/checkout/subscription [post]
func (r *BillingRouter) CreateSubscriptionCheckout(c *echo.Context) error {
	userID, err := requireSessionUser(c)
	if err != nil {
		return err
	}
	if _, ok := parseCheckoutProvider(c); !ok {
		return response.Fail(c, http.StatusBadRequest, "Solo se admite PayPal como pasarela de pago.")
	}
	if err := r.requirePayPalClient(c); err != nil {
		return err
	}
	return r.createPayPalSubscriptionCheckout(c, userID)
}

// @Schema StudentEntitlementSummary {"nullable":true,"properties":{"course_ids":{"items":{"type":"string"},"nullable":true,"type":"array"},"course_prices":{"additionalProperties":{"type":"integer"},"nullable":true,"type":"object"},"currency":{"type":"string"},"has_active_subscription":{"type":"boolean"},"subscription":{"nullable":true,"properties":{"cancel_at_period_end":{"type":"boolean"},"current_period_end":{"format":"date-time","nullable":true,"type":"string"},"status":{"type":"string"}},"title":"StudentSubscriptionDetail","type":"object"}},"title":"StudentEntitlementSummary","type":"object"}
// @Tags Facturación
// @Summary Consultar los derechos de acceso de la cuenta
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/billing/billing_router.go:GetMyEntitlements`.
// @ID get_api_v1_billing_entitlements_me
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/StudentEntitlementSummary"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/billing/entitlements/me [get]
func (r *BillingRouter) GetMyEntitlements(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	summary, err := r.store.ListStudentEntitlements(c.Request().Context(), userID)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron obtener los accesos.", err)
	}
	return c.JSON(http.StatusOK, summary)
}

// @Tags Facturación
// @Summary Procesar un evento de facturación
// @Description El proveedor debe autenticar el evento mediante su firma. No utiliza una sesión Bearer. Implementación: `internal/interface/api/rest/routes/billing/billing_router.go:HandleWebhook`.
// @ID post_api_v1_webhooks_payments_provider
// @Security Public
// @Params [{"name":"provider","in":"path","required":true,"schema":{"type":"string"}}]
// @Request {"required":true,"content":{"application/json":{"schema":{"type":"object","additionalProperties":true}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"type":"object","properties":{"received":{"type":"boolean"},"ignored":{"type":"boolean"},"already_processed":{},"order_id":{},"status":{}}}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"502":{"description":"El proveedor no respondió correctamente.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"503":{"description":"Servicio no disponible.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/webhooks/payments/{provider} [post]
func (r *BillingRouter) HandleWebhook(c *echo.Context) error {
	provider := strings.ToLower(strings.TrimSpace(c.Param("provider")))
	if provider != "paypal" {
		return response.Fail(c, http.StatusBadRequest, "Solo se admite PayPal como pasarela de pago.")
	}
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, maxWebhookBodyBytes))
	if err != nil || len(body) == 0 {
		return response.Fail(c, http.StatusBadRequest, "Cuerpo de webhook inválido.")
	}
	return r.handlePayPalWebhook(c, body)
}

func parseCheckoutProvider(c *echo.Context) (string, bool) {
	var req checkoutRequest
	_ = c.Bind(&req)
	p := strings.ToLower(strings.TrimSpace(req.Provider))
	if p != "" && p != "paypal" {
		return "", false
	}
	return "paypal", true
}

func writeOrderError(c *echo.Context, err error) error {
	switch {
	case errors.Is(err, infraRepo.ErrBillingStudentRequired):
		return response.Fail(c, http.StatusForbidden, "Solo los estudiantes activos pueden realizar compras.")
	case errors.Is(err, infraRepo.ErrCourseNotPurchasableReal), errors.Is(err, infraRepo.ErrOrderProviderMismatch):
		return response.Fail(c, http.StatusBadRequest, "El curso no está disponible para compra con esta pasarela.")
	case errors.Is(err, infraRepo.ErrCourseAlreadyOwned), errors.Is(err, infraRepo.ErrBillingIdempotencyConflict):
		return response.Fail(c, http.StatusConflict, err.Error())
	default:
		return response.Error(c, http.StatusInternalServerError, "No se pudo iniciar la orden de pago.", err)
	}
}

func orderResponse(o *entities.Order) map[string]any {
	return map[string]any{
		"order_id":     o.ID,
		"product_id":   o.ProductID,
		"provider":     o.Provider,
		"amount_cents": o.AmountCents,
		"currency":     o.Currency,
		"status":       o.Status,
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
