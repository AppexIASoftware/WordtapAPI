package user

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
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
	group.GET("/stumbles", r.ListGlobalStumbles, canViewStudents)
	group.GET("/sm2-policy", r.GetSM2Policy, canViewStudents)
	group.PUT("/sm2-policy", r.SaveSM2Policy, adminOnly)
	group.GET("/:id/vocabulary", r.ListStudentVocabulary, canViewStudents)
	group.POST("/reinforce", r.BulkReinforceStudents, canManageStatus)
	group.POST("/:id/reinforce", r.ReinforceStudent, canManageStatus)
}

type globalStumblesLister interface {
	ListGlobalStumbles(ctx context.Context, filter domainRepo.GlobalStumblesFilter) (*domainRepo.GlobalStumblesResult, error)
}

type globalReinforceTargetResolver interface {
	ResolveGlobalReinforceTargets(ctx context.Context, courseID, level, target string, terms []notificationdispatch.ReinforceTermInput) ([]string, error)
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

type platformStudentVocabLister interface {
	ListPlatformStudentVocabulary(
		ctx context.Context,
		studentID, courseID string,
		filter domainRepo.VocabularyFilterType,
		search string,
		limit, offset int,
	) ([]domainRepo.AdminStudentVocabularyItem, int64, []domainRepo.GlobalStumbleCourseOption, error)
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
	courseID := strings.TrimSpace(c.QueryParam("course_id"))

	var (
		items   []domainRepo.AdminStudentVocabularyItem
		total   int64
		courses []domainRepo.GlobalStumbleCourseOption
		err     error
	)
	if lister, ok := r.diagRepo.(platformStudentVocabLister); ok {
		items, total, courses, err = lister.ListPlatformStudentVocabulary(
			c.Request().Context(),
			studentID,
			courseID,
			q.Filter,
			q.Search,
			q.Limit,
			q.Offset,
		)
	} else {
		items, total, err = r.diagRepo.ListStudentVocabulary(
			c.Request().Context(),
			studentID,
			q.Filter,
			q.Search,
			q.Limit,
			q.Offset,
		)
	}
	if err != nil {
		if errors.Is(err, domainRepo.ErrStudentNotFound) {
			return response.Error(c, http.StatusNotFound, "Estudiante no encontrado.", err)
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo consultar el vocabulario del estudiante.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"items":   items,
		"total":   total,
		"limit":   q.Limit,
		"offset":  q.Offset,
		"courses": courses,
	})
}

type reinforceStudentRequest struct {
	Terms   []notificationdispatch.ReinforceTermInput `json:"terms"`
	GameKey string                                    `json:"game_key"`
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
		StudentIDs:   []string{studentID},
		Terms:        req.Terms,
		Title:        req.Title,
		Message:      req.Message,
		ActionURL:    notificationdispatch.BuildDailyReviewActionURL(req.GameKey),
		Personalized: true,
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

// ListGlobalStumbles handles GET /api/v1/admin/students/stumbles.
func (r *AdminDiagnosticsRouter) ListGlobalStumbles(c *echo.Context) error {
	policy := r.loadPolicy(c)
	minFail := policy.CriticalFailThreshold
	if raw := strings.TrimSpace(c.QueryParam("min_fail")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= -1 && parsed <= 100 {
			minFail = parsed
		}
	}

	if lister, ok := r.diagRepo.(globalStumblesLister); ok {
		res, err := lister.ListGlobalStumbles(c.Request().Context(), domainRepo.GlobalStumblesFilter{
			CourseID:    strings.TrimSpace(c.QueryParam("course_id")),
			Level:       strings.TrimSpace(c.QueryParam("level")),
			Search:      strings.TrimSpace(c.QueryParam("q")),
			MinFailRate: minFail,
			Limit:       24,
		})
		if err != nil {
			return response.Error(c, http.StatusInternalServerError, "No se pudieron consultar los términos críticos.", err)
		}
		if res != nil && res.Policy == nil {
			res.Policy = &policy
		}
		return c.JSON(http.StatusOK, res)
	}

	diag, err := r.diagRepo.GetGlobalDiagnostics(c.Request().Context(), minFail)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron consultar los términos críticos.", err)
	}
	courses := diag.Courses
	if courses == nil {
		courses = []domainRepo.GlobalStumbleCourseOption{}
	}
	return c.JSON(http.StatusOK, domainRepo.GlobalStumblesResult{
		Terms:   diag.CriticalTerms,
		Courses: courses,
		Policy:  &policy,
		TargetCounts: domainRepo.GlobalStumbleTargetCounts{
			All:        diag.StudentsTracked,
			Struggling: diag.AtRiskStudentsCount,
		},
		Threshold: minFail,
	})
}

type bulkReinforceStudentsRequest struct {
	Terms    []notificationdispatch.ReinforceTermInput `json:"terms"`
	CourseID string                                    `json:"course_id"`
	Level    string                                    `json:"level"`
	Target   string                                    `json:"target"`
	GameKey  string                                    `json:"game_key"`
	Title    string                                    `json:"title"`
	Message  string                                    `json:"message"`
}

// BulkReinforceStudents handles POST /api/v1/admin/students/reinforce for Admin and Moderator roles.
func (r *AdminDiagnosticsRouter) BulkReinforceStudents(c *echo.Context) error {
	var req bulkReinforceStudentsRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Datos de refuerzo grupal inválidos.", err)
	}
	if len(req.Terms) == 0 {
		return response.Fail(c, http.StatusBadRequest, "Selecciona al menos un término para reforzar.")
	}

	resolver, ok := r.diagRepo.(globalReinforceTargetResolver)
	if !ok {
		return response.Fail(c, http.StatusNotImplemented, "El repositorio actual no soporta segmentación global de estudiantes.")
	}

	target := strings.TrimSpace(req.Target)
	if target == "" {
		target = "struggling"
	}
	studentIDs, err := resolver.ResolveGlobalReinforceTargets(
		c.Request().Context(),
		req.CourseID,
		req.Level,
		target,
		req.Terms,
	)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron resolver los destinatarios del refuerzo.", err)
	}
	if len(studentIDs) == 0 {
		return response.Fail(c, http.StatusBadRequest, "No hay estudiantes activos que coincidan con los filtros seleccionados.")
	}

	res, err := r.reinforceHandler.Handle(c.Request().Context(), notificationdispatch.ReinforceStudentTermsCommand{
		StudentIDs:   studentIDs,
		Terms:        req.Terms,
		Title:        req.Title,
		Message:      req.Message,
		ActionURL:    notificationdispatch.BuildDailyReviewActionURL(req.GameKey),
		Personalized: true,
	})
	if err != nil {
		return response.Fail(c, http.StatusBadRequest, err.Error())
	}

	auditlog.Record(c, r.auditRepo, "students.bulk_reinforce.sent", "platform", "global_sm2", map[string]any{
		"students_affected": res.StudentsAffected,
		"terms_scheduled":   res.TermsScheduled,
		"devices_notified":  res.DevicesNotified,
		"target":            target,
		"course_id":         req.CourseID,
		"level":             req.Level,
		"summary":           "Refuerzo global SM-2 programado",
	})
	return c.JSON(http.StatusOK, res)
}
