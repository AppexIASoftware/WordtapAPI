package user

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	settingCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/platform_setting/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/auditlog"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

// AdminDiagnosticsRouter exposes global SM-2 diagnostics, policy config, vocabulary detail, and student reinforcement.
type AdminDiagnosticsRouter struct {
	diagRepo         domainRepo.AdminDiagnosticsRepository
	settingRepo      domainRepo.PlatformSettingRepository
	setSetting       *settingCmd.SetPlatformSettingHandler
	reinforceHandler *notificationdispatch.ReinforceStudentTermsHandler
	auditRepo        domainRepo.AuditRepository
}

// NewAdminDiagnosticsRouter constructs an AdminDiagnosticsRouter.
func NewAdminDiagnosticsRouter(
	diagRepo domainRepo.AdminDiagnosticsRepository,
	settingRepo domainRepo.PlatformSettingRepository,
	setSetting *settingCmd.SetPlatformSettingHandler,
	reinforceHandler *notificationdispatch.ReinforceStudentTermsHandler,
) *AdminDiagnosticsRouter {
	return &AdminDiagnosticsRouter{
		diagRepo:         diagRepo,
		settingRepo:      settingRepo,
		setSetting:       setSetting,
		reinforceHandler: reinforceHandler,
	}
}

// WithAuditRepo attaches an AuditRepository for policy updates and reinforcement actions.
func (r *AdminDiagnosticsRouter) WithAuditRepo(repo domainRepo.AuditRepository) *AdminDiagnosticsRouter {
	r.auditRepo = repo
	return r
}

// RegisterRoutes mounts diagnostics, SM-2 policy, student vocabulary, and reinforce endpoints under /api/v1/admin/students.
func (r *AdminDiagnosticsRouter) RegisterRoutes(
	v1 *echo.Group,
	authRequired echo.MiddlewareFunc,
	canViewStudents echo.MiddlewareFunc,
	canManageStatus echo.MiddlewareFunc,
	adminOnly echo.MiddlewareFunc,
) {
	group := v1.Group("/admin/students")
	group.Use(authRequired)
	group.GET("/diagnostics", r.GetGlobalDiagnostics, canViewStudents)
	group.GET("/sm2-policy", r.GetSM2Policy, canViewStudents)
	group.PUT("/sm2-policy", r.SaveSM2Policy, adminOnly)
	group.GET("/:id/vocabulary", r.ListStudentVocabulary, canViewStudents)
	group.POST("/:id/reinforce", r.ReinforceStudent, canManageStatus)
}

func (r *AdminDiagnosticsRouter) loadPolicy(c *echo.Context) entities.SM2Policy {
	if r.settingRepo == nil {
		return entities.DefaultSM2Policy()
	}
	setting, err := r.settingRepo.Get(c.Request().Context(), entities.SettingKeySM2Policy)
	if err != nil || setting == nil {
		return entities.DefaultSM2Policy()
	}
	return entities.ParseSM2PolicyJSON(setting.Value)
}

// GetGlobalDiagnostics handles GET /api/v1/admin/students/diagnostics.
func (r *AdminDiagnosticsRouter) GetGlobalDiagnostics(c *echo.Context) error {
	policy := r.loadPolicy(c)
	diag, err := r.diagRepo.GetGlobalDiagnostics(c.Request().Context(), policy.CriticalFailThreshold)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo consultar el diagnóstico global.", err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"diagnostics": diag,
		"policy":      policy,
	})
}

// GetSM2Policy handles GET /api/v1/admin/students/sm2-policy.
func (r *AdminDiagnosticsRouter) GetSM2Policy(c *echo.Context) error {
	return c.JSON(http.StatusOK, r.loadPolicy(c))
}

// SaveSM2Policy handles PUT /api/v1/admin/students/sm2-policy.
func (r *AdminDiagnosticsRouter) SaveSM2Policy(c *echo.Context) error {
	var req entities.SM2Policy
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Formato de política SM-2 inválido.", err)
	}
	validated, err := entities.ValidateSM2Policy(req)
	if err != nil {
		return response.Fail(c, http.StatusBadRequest, err.Error())
	}
	raw, err := json.Marshal(validated)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo serializar la configuración.", err)
	}
	if err := r.setSetting.Handle(c.Request().Context(), settingCmd.SetPlatformSettingCommand{
		Key:   entities.SettingKeySM2Policy,
		Value: string(raw),
	}); err != nil {
		return response.Error(c, http.StatusBadRequest, err.Error(), err)
	}

	auditlog.Record(c, r.auditRepo, "sm2.policy.updated", "platform_setting", entities.SettingKeySM2Policy, map[string]any{
		"policy":  validated,
		"summary": "Política global de repaso espaciado actualizada",
	})
	return c.JSON(http.StatusOK, validated)
}

// ListStudentVocabulary handles GET /api/v1/admin/students/:id/vocabulary.
func (r *AdminDiagnosticsRouter) ListStudentVocabulary(c *echo.Context) error {
	studentID := strings.TrimSpace(c.Param("id"))
	if studentID == "" {
		return response.Fail(c, http.StatusBadRequest, "Identificador de estudiante inválido.")
	}

	q := domainRepo.ParseStudentVocabularyQuery(
		c.QueryParam("filter"),
		c.QueryParam("q"),
		c.QueryParam("limit"),
		c.QueryParam("offset"),
	)

	items, total, err := r.diagRepo.ListStudentVocabulary(
		c.Request().Context(),
		studentID,
		q.Filter,
		q.Search,
		q.Limit,
		q.Offset,
	)
	if err != nil {
		if errors.Is(err, domainRepo.ErrStudentNotFound) {
			return response.Error(c, http.StatusNotFound, "Estudiante no encontrado.", err)
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo consultar el vocabulario del estudiante.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"items":  items,
		"total":  total,
		"limit":  q.Limit,
		"offset": q.Offset,
	})
}

type reinforceStudentRequest struct {
	Terms   []notificationdispatch.ReinforceTermInput `json:"terms"`
	Title   string                                    `json:"title"`
	Message string                                    `json:"message"`
}

// ReinforceStudent handles POST /api/v1/admin/students/:id/reinforce.
func (r *AdminDiagnosticsRouter) ReinforceStudent(c *echo.Context) error {
	studentID := strings.TrimSpace(c.Param("id"))
	if studentID == "" {
		return response.Fail(c, http.StatusBadRequest, "Identificador de estudiante inválido.")
	}

	var req reinforceStudentRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Datos de refuerzo inválidos.", err)
	}

	res, err := r.reinforceHandler.Handle(c.Request().Context(), notificationdispatch.ReinforceStudentTermsCommand{
		StudentIDs: []string{studentID},
		Terms:      req.Terms,
		Title:      req.Title,
		Message:    req.Message,
	})
	if err != nil {
		return response.Fail(c, http.StatusBadRequest, err.Error())
	}

	auditlog.Record(c, r.auditRepo, "student.reinforce.sent", "user", studentID, map[string]any{
		"terms_scheduled":  res.TermsScheduled,
		"devices_notified": res.DevicesNotified,
		"summary":          "Refuerzo de vocabulario programado y notificado al estudiante",
	})
	return c.JSON(http.StatusOK, res)
}
