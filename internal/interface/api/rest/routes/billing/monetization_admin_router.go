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

func (r *MonetizationAdminRouter) SettleOrder(c *echo.Context) error {
	return r.handleSettle(c, "", strings.TrimSpace(c.Param("orderId")))
}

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
