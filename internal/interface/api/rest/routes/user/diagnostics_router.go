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
// @Schema AdminGlobalDiagnostics {"nullable":true,"properties":{"at_risk_students":{"items":{"properties":{"accuracy_percent":{},"due_count":{},"email":{},"id":{},"last_activity_date":{},"learning_level":{},"name":{},"total_attempts":{}},"title":"AdminAtRiskStudent","type":"object"},"nullable":true,"type":"array"},"at_risk_students_count":{"type":"integer"},"avg_accuracy_percent":{"type":"integer"},"courses":{"items":{"properties":{"id":{},"title":{}},"title":"GlobalStumbleCourseOption","type":"object"},"nullable":true,"type":"array"},"critical_terms":{"items":{"properties":{"affected_students":{},"avg_ease_factor":{},"course_id":{},"course_title":{},"fail_rate_percent":{},"item_id":{},"item_kind":{},"term":{},"total_attempts":{},"translation":{}},"title":"AdminGlobalCriticalTerm","type":"object"},"nullable":true,"type":"array"},"critical_threshold":{"type":"integer"},"students_tracked":{"type":"integer"},"total_due_reviews":{"type":"integer"},"total_vocab_records":{"type":"integer"}},"title":"AdminGlobalDiagnostics","type":"object"}
// @Schema SM2PolicyForGetAdminStudentsSm2PolicyResponse {"properties":{"auto_reminder_cooldown_hours":{"type":"integer"},"auto_reminder_enabled":{"type":"boolean"},"auto_reminder_min_due":{"type":"integer"},"critical_fail_threshold":{"type":"integer"},"first_interval_days":{"type":"integer"},"initial_ease_factor":{"type":"number"},"min_ease_factor":{"type":"number"},"second_interval_days":{"type":"integer"}},"title":"SM2PolicyForGetAdminStudentsSm2PolicyResponse","type":"object"}
// @Operation get /api/v1/admin/students/diagnostics {"tags":["Usuarios y estudiantes"],"summary":"Consultar admin/students/diagnostics","description":"Acceso: sesión Bearer requerida. Requiere permiso para consultar estudiantes. Implementación: `internal/interface/api/rest/routes/user/diagnostics_router.go:GetGlobalDiagnostics`.","operationId":"get_api_v1_admin_students_diagnostics","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"diagnostics":{"$ref":"#/components/schemas/AdminGlobalDiagnostics"},"policy":{"$ref":"#/components/schemas/SM2PolicyForGetAdminStudentsSm2PolicyResponse"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}}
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
// @Operation get /api/v1/admin/students/sm2-policy {"tags":["Usuarios y estudiantes"],"summary":"Consultar admin/students/sm2-policy","description":"Acceso: sesión Bearer requerida. Requiere permiso para consultar estudiantes. Implementación: `internal/interface/api/rest/routes/user/diagnostics_router.go:GetSM2Policy`.","operationId":"get_api_v1_admin_students_sm2_policy","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/SM2PolicyForGetAdminStudentsSm2PolicyResponse"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}}
func (r *AdminDiagnosticsRouter) GetSM2Policy(c *echo.Context) error {
	return c.JSON(http.StatusOK, r.loadPolicy(c))
}

// SaveSM2Policy handles PUT /api/v1/admin/students/sm2-policy.
// @Schema PutAdminStudentsSm2PolicyRequest {"type":"object","properties":{"initial_ease_factor":{"type":"number"},"min_ease_factor":{"type":"number"},"first_interval_days":{"type":"integer"},"second_interval_days":{"type":"integer"},"critical_fail_threshold":{"type":"integer"},"auto_reminder_enabled":{"type":"boolean"},"auto_reminder_min_due":{"type":"integer"},"auto_reminder_cooldown_hours":{"type":"integer"}}}
// @Operation put /api/v1/admin/students/sm2-policy {"tags":["Usuarios y estudiantes"],"summary":"Guardar admin/students/sm2-policy","description":"Acceso: sesión Bearer requerida. Administrador. Implementación: `internal/interface/api/rest/routes/user/diagnostics_router.go:SaveSM2Policy`.","operationId":"put_api_v1_admin_students_sm2_policy","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/SM2PolicyForGetAdminStudentsSm2PolicyResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}},"requestBody":{"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PutAdminStudentsSm2PolicyRequest"}}}}}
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
// @Schema AdminStudentsByIdVocabularyResponse {"properties":{"courses":{"items":{"properties":{"id":{"type":"string"},"title":{"type":"string"}},"title":"GlobalStumbleCourseOption","type":"object"},"nullable":true,"type":"array"},"items":{"items":{"$ref":"#/components/schemas/AdminStudentVocabularyItem"},"nullable":true,"type":"array"},"limit":{"type":"integer"},"offset":{"type":"integer"},"total":{"type":"integer"}},"type":"object"}
// @Schema AdminStudentVocabularyItem {"properties":{"ease_factor":{"type":"number"},"fail_rate_percent":{"type":"integer"},"id":{"type":"string"},"interval_days":{"type":"integer"},"is_difficult":{"type":"boolean"},"item_id":{"type":"string"},"item_kind":{"type":"string"},"last_reviewed_at":{"format":"date-time","nullable":true,"type":"string"},"next_review_date":{"format":"date-time","nullable":true,"type":"string"},"repetition_number":{"type":"integer"},"status":{"type":"string"},"term":{"type":"string"},"times_correct":{"type":"integer"},"times_seen":{"type":"integer"},"translation":{"type":"string"}},"title":"AdminStudentVocabularyItem","type":"object"}
// @Tags Usuarios y estudiantes
// @Summary Listar admin/students/{id}/vocabulary
// @Description Acceso: sesión Bearer requerida. Requiere permiso para consultar estudiantes. Implementación: `internal/interface/api/rest/routes/user/diagnostics_router.go:ListStudentVocabulary`.
// @ID get_api_v1_admin_students_id_vocabulary
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}},{"name":"filter","in":"query","schema":{"type":"string"}},{"name":"q","in":"query","schema":{"type":"string"}},{"name":"limit","in":"query","schema":{"type":"string"}},{"name":"offset","in":"query","schema":{"type":"string"}},{"name":"course_id","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/AdminStudentsByIdVocabularyResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/students/{id}/vocabulary [get]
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
// @Tags Usuarios y estudiantes
// @Summary Enviar refuerzo admin/students/{id}/reinforce
// @Description Acceso: sesión Bearer requerida. Requiere permiso para gestionar el estado del estudiante. Implementación: `internal/interface/api/rest/routes/user/diagnostics_router.go:ReinforceStudent`.
// @ID post_api_v1_admin_students_id_reinforce
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostAdminStudentsByIdReinforceRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/ReinforceStudentTermsResult"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/admin/students/{id}/reinforce [post]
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
// @Schema NullableStudentStumblesResult {"nullable":true,"properties":{"courses":{"items":{"properties":{"id":{"type":"string"},"title":{"type":"string"}},"title":"GlobalStumbleCourseOption","type":"object"},"nullable":true,"type":"array"},"policy":{"$ref":"#/components/schemas/SM2PolicyForGetAdminStudentsStumblesResponsePolicy"},"target_counts":{"properties":{"all":{"type":"integer"},"struggling":{"type":"integer"}},"title":"GlobalStumbleTargetCounts","type":"object"},"terms":{"items":{"$ref":"#/components/schemas/AdminGlobalCriticalTerm"},"nullable":true,"type":"array"},"threshold":{"type":"integer"}},"title":"NullableStudentStumblesResult","type":"object"}
// @Schema StudentStumblesResult {"properties":{"courses":{"items":{"properties":{"id":{"type":"string"},"title":{"type":"string"}},"title":"GlobalStumbleCourseOption","type":"object"},"nullable":true,"type":"array"},"policy":{"$ref":"#/components/schemas/SM2PolicyForGetAdminStudentsStumblesResponsePolicy"},"target_counts":{"properties":{"all":{"type":"integer"},"struggling":{"type":"integer"}},"title":"GlobalStumbleTargetCounts","type":"object"},"terms":{"items":{"$ref":"#/components/schemas/AdminGlobalCriticalTerm"},"nullable":true,"type":"array"},"threshold":{"type":"integer"}},"title":"StudentStumblesResult","type":"object"}
// @Schema SM2PolicyForGetAdminStudentsStumblesResponsePolicy {"nullable":true,"properties":{"auto_reminder_cooldown_hours":{"type":"integer"},"auto_reminder_enabled":{"type":"boolean"},"auto_reminder_min_due":{"type":"integer"},"critical_fail_threshold":{"type":"integer"},"first_interval_days":{"type":"integer"},"initial_ease_factor":{"type":"number"},"min_ease_factor":{"type":"number"},"second_interval_days":{"type":"integer"}},"title":"SM2PolicyForGetAdminStudentsStumblesResponsePolicy","type":"object"}
// @Schema AdminGlobalCriticalTerm {"properties":{"affected_students":{"type":"integer"},"avg_ease_factor":{"type":"number"},"course_id":{"type":"string"},"course_title":{"type":"string"},"fail_rate_percent":{"type":"integer"},"item_id":{"type":"string"},"item_kind":{"type":"string"},"term":{"type":"string"},"total_attempts":{"type":"integer"},"translation":{"type":"string"}},"title":"AdminGlobalCriticalTerm","type":"object"}
// @Tags Usuarios y estudiantes
// @Summary Listar admin/students/stumbles
// @Description Acceso: sesión Bearer requerida. Requiere permiso para consultar estudiantes. Implementación: `internal/interface/api/rest/routes/user/diagnostics_router.go:ListGlobalStumbles`.
// @ID get_api_v1_admin_students_stumbles
// @Security BearerAuth
// @Params [{"name":"min_fail","in":"query","schema":{"type":"integer"}},{"name":"course_id","in":"query","schema":{"type":"string"}},{"name":"level","in":"query","schema":{"type":"string"}},{"name":"q","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"anyOf":[{"$ref":"#/components/schemas/NullableStudentStumblesResult"},{"$ref":"#/components/schemas/StudentStumblesResult"}]}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/students/stumbles [get]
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
// @Schema PostAdminStudentsReinforceRequest {"type":"object","properties":{"terms":{"type":"array","items":{"type":"object","properties":{"item_id":{"type":"string"},"item_kind":{"type":"string"},"term":{"type":"string"}}}},"course_id":{"type":"string"},"level":{"type":"string"},"target":{"type":"string"},"game_key":{"type":"string"},"title":{"type":"string"},"message":{"type":"string"}}}
// @Tags Usuarios y estudiantes
// @Summary Operar sobre admin/students/reinforce
// @Description Acceso: sesión Bearer requerida. Requiere permiso para gestionar el estado del estudiante. Implementación: `internal/interface/api/rest/routes/user/diagnostics_router.go:BulkReinforceStudents`.
// @ID post_api_v1_admin_students_reinforce
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostAdminStudentsReinforceRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/ReinforceStudentTermsResult"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"501":{"description":"Not Implemented","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/students/reinforce [post]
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
