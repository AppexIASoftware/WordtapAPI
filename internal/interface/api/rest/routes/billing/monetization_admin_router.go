package billing

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	settingCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/platform_setting/commands"
	courseCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	infraRepo "github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type MonetizationOverviewStore interface {
	ListMonetizationOverviewCourses(ctx context.Context, instructorID string) ([]infraRepo.AdminMonetizationCourseRow, error)
	ListAdminBillingPayments(ctx context.Context, instructorID string, limit int) (*infraRepo.AdminBillingPaymentsSummary, error)
	SettleCourseOrders(ctx context.Context, adminUserID, teacherID, orderID, reference string) (int64, error)
}

type PlansConfigDTO struct {
	SubPrice        float64 `json:"subPrice"`
	SubPriceUsd     float64 `json:"subPriceUsd"`
	ExchangeRatePen float64 `json:"exchangeRatePen"`
	TrialDays       int     `json:"trialDays"`
	FreeLives       int     `json:"freeLives"`
	CourseMin       float64 `json:"courseMin"`
	CourseMax       float64 `json:"courseMax"`
	TeacherSplit    int     `json:"teacherSplit"`
	PlatformSplit   int     `json:"platformSplit"`
	Currency        string  `json:"currency"`
	Gateways        any     `json:"gateways,omitempty"`
}

type AdMobConfigDTO struct {
	InterstitialFreq int  `json:"interstitialFreq"`
	BannersEnabled   bool `json:"bannersEnabled"`
	RewardedEnabled  bool `json:"rewardedEnabled"`
}

type MonetizationAdminRouter struct {
	store       MonetizationOverviewStore
	settingRepo domainRepo.PlatformSettingRepository
}

func NewMonetizationAdminRouter(store MonetizationOverviewStore, settingRepo domainRepo.PlatformSettingRepository) *MonetizationAdminRouter {
	return &MonetizationAdminRouter{store: store, settingRepo: settingRepo}
}

func (r *MonetizationAdminRouter) RegisterRoutes(v1 *echo.Group, authMiddleware, instructorOrAdmin, adminOnly echo.MiddlewareFunc) {
	v1.GET("/admin/monetization/overview", r.GetOverview, authMiddleware, instructorOrAdmin)
	v1.GET("/admin/monetization/payments", r.GetPayments, authMiddleware, instructorOrAdmin)
	v1.GET("/admin/monetization/teachers/:teacherId", r.GetTeacherDetail, authMiddleware, instructorOrAdmin)
	v1.POST("/admin/monetization/orders/:orderId/settle", r.SettleOrder, authMiddleware, adminOnly)
	v1.POST("/admin/monetization/teachers/:teacherId/settle", r.SettleTeacherOrders, authMiddleware, adminOnly)
}

type settlePayoutRequest struct {
	Reference string `json:"reference"`
}

// @Tags Facturación
// @Summary Liquidar admin/monetization/orders/{orderId}/settle
// @Description Acceso: sesión Bearer requerida. Administrador. Implementación: `internal/interface/api/rest/routes/billing/monetization_admin_router.go:SettleOrder`.
// @ID post_api_v1_admin_monetization_orders_orderId_settle
// @Security BearerAuth
// @Params [{"name":"orderId","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"type":"object","properties":{"settled":{},"settled_count":{}}}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/monetization/orders/{orderId}/settle [post]
func (r *MonetizationAdminRouter) SettleOrder(c *echo.Context) error {
	return r.handleSettle(c, "", strings.TrimSpace(c.Param("orderId")))
}

// @Tags Facturación
// @Summary Liquidar admin/monetization/teachers/{teacherId}/settle
// @Description Acceso: sesión Bearer requerida. Administrador. Implementación: `internal/interface/api/rest/routes/billing/monetization_admin_router.go:SettleTeacherOrders`.
// @ID post_api_v1_admin_monetization_teachers_teacherId_settle
// @Security BearerAuth
// @Params [{"name":"teacherId","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"type":"object","properties":{"settled":{},"settled_count":{}}}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/monetization/teachers/{teacherId}/settle [post]
func (r *MonetizationAdminRouter) SettleTeacherOrders(c *echo.Context) error {
	return r.handleSettle(c, strings.TrimSpace(c.Param("teacherId")), "")
}

func (r *MonetizationAdminRouter) handleSettle(c *echo.Context, teacherID, orderID string) error {
	userID, _, role, err := adminActorScope(c)
	if err != nil {
		return err
	}
	if role != entities.RoleAdmin {
		return response.Fail(c, http.StatusForbidden, "Solo el administrador puede registrar liquidaciones docentes.")
	}
	if teacherID == "" && orderID == "" {
		return response.Fail(c, http.StatusBadRequest, "Identificador de orden o docente requerido.")
	}
	var req settlePayoutRequest
	_ = c.Bind(&req)
	settledCount, err := r.store.SettleCourseOrders(c.Request().Context(), userID, teacherID, orderID, req.Reference)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo registrar la liquidación manual.", err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"settled":       settledCount > 0,
		"settled_count": settledCount,
	})
}

func adminActorScope(c *echo.Context) (string, string, entities.UserRole, error) {
	rawUserID, _ := c.Get("user_id").(string)
	userID := strings.TrimSpace(rawUserID)
	if userID == "" {
		return "", "", "", response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	roleStr, _ := c.Get("user_role").(string)
	role := entities.UserRole(strings.ToLower(strings.TrimSpace(roleStr)))
	scopedTeacherID := ""
	if role == entities.RoleInstructor {
		scopedTeacherID = userID
	}
	return userID, scopedTeacherID, role, nil
}

// @Schema AdminBillingPaymentsSummaryForGetAdminMonetizationPaymentsResponse {"nullable":true,"properties":{"active_subscriptions":{"type":"integer"},"payments":{"items":{"$ref":"#/components/schemas/AdminBillingPaymentRowForGetAdminMonetizationPaymentsResponsePayments"},"nullable":true,"type":"array"},"total_approved_pen_cents":{"type":"integer"},"total_approved_platform_pen_cents":{"type":"integer"},"total_approved_teacher_pen_cents":{"type":"integer"},"total_approved_usd_cents":{"type":"integer"},"total_pending_teacher_pen_cents":{"type":"integer"},"total_settled_teacher_pen_cents":{"type":"integer"},"trialing_subscriptions":{"type":"integer"}},"title":"AdminBillingPaymentsSummaryForGetAdminMonetizationPaymentsResponse","type":"object"}
// @Schema AdminBillingPaymentRowForGetAdminMonetizationPaymentsResponsePayments {"properties":{"amount_cents":{"type":"integer"},"attempts":{"type":"integer"},"course_id":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"currency":{"type":"string"},"id":{"type":"string"},"paid_at":{"format":"date-time","nullable":true,"type":"string"},"payout_reference":{"nullable":true,"type":"string"},"payout_status":{"type":"string"},"platform_amount_cents":{"type":"integer"},"product_title":{"type":"string"},"product_type":{"type":"string"},"provider":{"type":"string"},"provider_checkout_id":{"nullable":true,"type":"string"},"settled_at":{"format":"date-time","nullable":true,"type":"string"},"status":{"type":"string"},"subscription_status":{"type":"string"},"teacher_amount_cents":{"type":"integer"},"teacher_id":{"type":"string"},"teacher_name":{"type":"string"},"teacher_split_pct":{"type":"integer"},"user_email":{"type":"string"},"user_id":{"type":"string"},"user_name":{"type":"string"}},"title":"AdminBillingPaymentRowForGetAdminMonetizationPaymentsResponsePayments","type":"object"}
// @Tags Facturación
// @Summary Consultar admin/monetization/payments
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/billing/monetization_admin_router.go:GetPayments`.
// @ID get_api_v1_admin_monetization_payments
// @Security BearerAuth
// @Params [{"name":"limit","in":"query","schema":{"type":"integer"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/AdminBillingPaymentsSummaryForGetAdminMonetizationPaymentsResponse"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/monetization/payments [get]
func (r *MonetizationAdminRouter) GetPayments(c *echo.Context) error {
	_, scopedTeacherID, _, err := adminActorScope(c)
	if err != nil {
		return err
	}
	limit := 30
	if rawLimit := strings.TrimSpace(c.QueryParam("limit")); rawLimit != "" {
		if parsed, pErr := strconv.Atoi(rawLimit); pErr == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	summary, err := r.store.ListAdminBillingPayments(c.Request().Context(), scopedTeacherID, limit)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar los pagos.", err)
	}
	return c.JSON(http.StatusOK, summary)
}

// @Schema AdminMonetizationOverviewResponse {"properties":{"admob_config":{"properties":{"bannersEnabled":{"type":"boolean"},"interstitialFreq":{"type":"integer"},"rewardedEnabled":{"type":"boolean"}},"title":"AdMobConfigDTO","type":"object"},"courses":{"items":{"$ref":"#/components/schemas/AdminMonetizationCourseRow"},"nullable":true,"type":"array"},"currency":{"type":"string"},"plans_config":{"$ref":"#/components/schemas/PlansConfigDTO"}},"type":"object"}
// @Schema AdminMonetizationCourseRow {"properties":{"access_tier":{"type":"string"},"author_id":{"type":"string"},"author_name":{"type":"string"},"currency":{"type":"string"},"id":{"type":"string"},"level":{"type":"string"},"pending_teacher_revenue_cents":{"type":"integer"},"platform_revenue_cents":{"type":"integer"},"price_cents":{"type":"integer"},"revenue_cents":{"type":"integer"},"sales":{"type":"integer"},"settled_teacher_revenue_cents":{"type":"integer"},"status":{"type":"string"},"teacher_revenue_cents":{"type":"integer"},"title":{"type":"string"}},"title":"AdminMonetizationCourseRow","type":"object"}
// @Schema PlansConfigDTO {"properties":{"courseMax":{"type":"number"},"courseMin":{"type":"number"},"currency":{"type":"string"},"exchangeRatePen":{"type":"number"},"freeLives":{"type":"integer"},"gateways":{},"platformSplit":{"type":"integer"},"subPrice":{"type":"number"},"subPriceUsd":{"type":"number"},"teacherSplit":{"type":"integer"},"trialDays":{"type":"integer"}},"title":"PlansConfigDTO","type":"object"}
// @Tags Facturación
// @Summary Consultar admin/monetization/overview
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/billing/monetization_admin_router.go:GetOverview`.
// @ID get_api_v1_admin_monetization_overview
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/AdminMonetizationOverviewResponse"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/monetization/overview [get]
func (r *MonetizationAdminRouter) GetOverview(c *echo.Context) error {
	_, scopedTeacherID, role, err := adminActorScope(c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	plans, admob := loadMonetizationConfigs(ctx, r.settingRepo, role == entities.RoleAdmin)

	courses, err := r.store.ListMonetizationOverviewCourses(ctx, scopedTeacherID)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar el resumen de monetización.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"currency":     entities.CurrencyPEN,
		"plans_config": plans,
		"admob_config": admob,
		"courses":      courses,
	})
}

// @Schema AdminMonetizationTeachersByTeacherIdResponse {"properties":{"courses":{"items":{"$ref":"#/components/schemas/AdminMonetizationCourseRow"},"nullable":true,"type":"array"},"currency":{"type":"string"},"payments_summary":{"$ref":"#/components/schemas/AdminBillingPaymentsSummaryForGetAdminMonetizationTeachersByTeacherIdResponsePaymentsSummary"},"plans_config":{"$ref":"#/components/schemas/PlansConfigDTO"},"teacher_id":{"type":"string"},"teacher_name":{"type":"string"}},"type":"object"}
// @Schema AdminBillingPaymentsSummaryForGetAdminMonetizationTeachersByTeacherIdResponsePaymentsSummary {"nullable":true,"properties":{"active_subscriptions":{"type":"integer"},"payments":{"items":{"$ref":"#/components/schemas/AdminBillingPaymentRowForGetAdminMonetizationTeachersByTeacherIdResponsePaymentsSummaryPayments"},"nullable":true,"type":"array"},"total_approved_pen_cents":{"type":"integer"},"total_approved_platform_pen_cents":{"type":"integer"},"total_approved_teacher_pen_cents":{"type":"integer"},"total_approved_usd_cents":{"type":"integer"},"total_pending_teacher_pen_cents":{"type":"integer"},"total_settled_teacher_pen_cents":{"type":"integer"},"trialing_subscriptions":{"type":"integer"}},"title":"AdminBillingPaymentsSummaryForGetAdminMonetizationTeachersByTeacherIdResponsePaymentsSummary","type":"object"}
// @Schema AdminBillingPaymentRowForGetAdminMonetizationTeachersByTeacherIdResponsePaymentsSummaryPayments {"properties":{"amount_cents":{},"attempts":{},"course_id":{},"created_at":{},"currency":{},"id":{},"paid_at":{},"payout_reference":{},"payout_status":{},"platform_amount_cents":{},"product_title":{},"product_type":{},"provider":{},"provider_checkout_id":{},"settled_at":{},"status":{},"subscription_status":{},"teacher_amount_cents":{},"teacher_id":{},"teacher_name":{},"teacher_split_pct":{},"user_email":{},"user_id":{},"user_name":{}},"title":"AdminBillingPaymentRowForGetAdminMonetizationTeachersByTeacherIdResponsePaymentsSummaryPayments","type":"object"}
// @Tags Facturación
// @Summary Consultar admin/monetization/teachers/{teacherId}
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/billing/monetization_admin_router.go:GetTeacherDetail`.
// @ID get_api_v1_admin_monetization_teachers_teacherId
// @Security BearerAuth
// @Params [{"name":"teacherId","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/AdminMonetizationTeachersByTeacherIdResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/monetization/teachers/{teacherId} [get]
func (r *MonetizationAdminRouter) GetTeacherDetail(c *echo.Context) error {
	userID, _, role, err := adminActorScope(c)
	if err != nil {
		return err
	}
	teacherID := strings.TrimSpace(c.Param("teacherId"))
	if teacherID == "" {
		return response.Fail(c, http.StatusBadRequest, "Identificador de docente requerido.")
	}
	if role == entities.RoleInstructor && teacherID != userID {
		return response.Fail(c, http.StatusForbidden, "No tienes permiso para ver las finanzas de otro docente.")
	}

	ctx := c.Request().Context()
	plans, _ := loadMonetizationConfigs(ctx, r.settingRepo, false)
	courses, err := r.store.ListMonetizationOverviewCourses(ctx, teacherID)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar los cursos del docente.", err)
	}
	paymentsSummary, err := r.store.ListAdminBillingPayments(ctx, teacherID, 50)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar los pagos del docente.", err)
	}

	teacherName := ""
	if len(courses) > 0 {
		teacherName = courses[0].AuthorName
	}

	return c.JSON(http.StatusOK, map[string]any{
		"teacher_id":       teacherID,
		"teacher_name":     teacherName,
		"currency":         entities.CurrencyPEN,
		"plans_config":     plans,
		"courses":          courses,
		"payments_summary": paymentsSummary,
	})
}

func loadMonetizationConfigs(ctx context.Context, repo domainRepo.PlatformSettingRepository, isAdmin bool) (PlansConfigDTO, AdMobConfigDTO) {
	plans := PlansConfigDTO{
		SubPrice:        29.90,
		ExchangeRatePen: 3.75,
		SubPriceUsd:     7.97,
		TrialDays:       7,
		FreeLives:       5,
		CourseMin:       20.00,
		CourseMax:       199.90,
		TeacherSplit:    70,
		PlatformSplit:   30,
		Currency:        entities.CurrencyPEN,
	}
	defaultPayPalGateway := map[string]any{
		"paypal": map[string]string{"mode": "subscriptions", "currency": entities.CurrencyUSD},
	}
	if isAdmin {
		plans.Gateways = defaultPayPalGateway
	}
	admob := AdMobConfigDTO{
		InterstitialFreq: 3,
		BannersEnabled:   true,
		RewardedEnabled:  true,
	}
	if repo == nil {
		return plans, admob
	}

	settings, err := repo.GetAll(ctx)
	if err != nil {
		return plans, admob
	}

	hasPlansJSON := false
	minPriceCents := 0
	for _, s := range settings {
		switch s.Key {
		case settingCmd.SettingKeyMonetizationPlans:
			var parsed PlansConfigDTO
			if err := json.Unmarshal([]byte(s.Value), &parsed); err == nil && parsed.SubPrice > 0 {
				if isAdmin {
					ppGateway := defaultPayPalGateway["paypal"]
					if gwMap, ok := parsed.Gateways.(map[string]any); ok {
						if existingPP, hasPP := gwMap["paypal"]; hasPP && existingPP != nil {
							ppGateway = existingPP
						}
					}
					parsed.Gateways = map[string]any{"paypal": ppGateway}
				} else {
					parsed.Gateways = nil
				}
				if parsed.ExchangeRatePen <= 0 {
					parsed.ExchangeRatePen = plans.ExchangeRatePen
				}
				if parsed.SubPriceUsd <= 0 {
					parsed.SubPriceUsd = computeUsdFromPen(parsed.SubPrice, parsed.ExchangeRatePen)
				}
				parsed.Currency = entities.CurrencyPEN
				plans = parsed
				hasPlansJSON = true
			}
		case settingCmd.SettingKeyMonetizationAdMob:
			var parsed AdMobConfigDTO
			if err := json.Unmarshal([]byte(s.Value), &parsed); err == nil && parsed.InterstitialFreq >= 1 {
				admob = parsed
			}
		case courseCmd.CourseMinPriceSettingKey:
			if v, err := strconv.Atoi(strings.TrimSpace(s.Value)); err == nil && v > 0 {
				minPriceCents = v
			}
		}
	}
	if !hasPlansJSON && minPriceCents > 0 {
		plans.CourseMin = float64(minPriceCents) / 100.0
	}
	if plans.ExchangeRatePen <= 0 {
		plans.ExchangeRatePen = 3.75
	}
	if plans.SubPriceUsd <= 0 {
		plans.SubPriceUsd = computeUsdFromPen(plans.SubPrice, plans.ExchangeRatePen)
	}
	return plans, admob
}

func computeUsdFromPen(pen, fx float64) float64 {
	if fx <= 0 {
		fx = 3.75
	}
	usd := math.Round((pen/fx)*100) / 100
	if usd < 1.0 {
		return 1.0
	}
	return usd
}
