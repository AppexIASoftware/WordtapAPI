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
	SyncPayPalSubscriptionWebhook(ctx context.Context, params infraRepo.PayPalWebhookSyncParams) (*infraRepo.WebhookProcessResult, error)
}

type SimulatedCourseLister interface {
	ListPurchasedCourseIDs(ctx context.Context, userID string) ([]string, error)
}

type BillingRouter struct {
	store        BillingStore
	settingRepo  domainRepo.PlatformSettingRepository
	simLister    SimulatedCourseLister
	simEnabled   bool
	paypalClient PayPalClient
}

func NewBillingRouter(store BillingStore, settingRepo domainRepo.PlatformSettingRepository) *BillingRouter {
	return &BillingRouter{
		store:       store,
		settingRepo: settingRepo,
	}
}

func (r *BillingRouter) WithSimulatedPurchases(lister SimulatedCourseLister, enabled bool) *BillingRouter {
	r.simLister = lister
	r.simEnabled = enabled
	return r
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

func (r *BillingRouter) CreateCourseCheckout(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	courseID := strings.TrimSpace(c.Param("courseId"))
	if userID == "" || courseID == "" {
		return response.Fail(c, http.StatusBadRequest, "Curso o sesión inválida.")
	}
	provider, ok := parseCheckoutProvider(c)
	if !ok {
		return response.Fail(c, http.StatusBadRequest, "Solo se admite PayPal como pasarela de pago.")
	}
	order, err := r.store.CreateCourseOrder(c.Request().Context(), userID, courseID, provider, c.Request().Header.Get("Idempotency-Key"))
	if err != nil {
		return writeOrderError(c, err)
	}
	return c.JSON(http.StatusCreated, orderResponse(order))
}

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

func (r *BillingRouter) GetMyEntitlements(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	summary, err := r.store.ListStudentEntitlements(c.Request().Context(), userID)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron obtener los accesos.", err)
	}
	if r.simEnabled && r.simLister != nil {
		if simIDs, sErr := r.simLister.ListPurchasedCourseIDs(c.Request().Context(), userID); sErr == nil && len(simIDs) > 0 {
			seen := make(map[string]struct{}, len(summary.CourseIDs))
			for _, id := range summary.CourseIDs {
				seen[id] = struct{}{}
			}
			for _, id := range simIDs {
				if _, exists := seen[id]; !exists {
					summary.CourseIDs = append(summary.CourseIDs, id)
				}
			}
		}
	}
	return c.JSON(http.StatusOK, summary)
}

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
