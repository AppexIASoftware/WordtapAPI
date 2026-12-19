package dashboard

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	dashQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/dashboard/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

// DashboardRouter exposes executive governance dashboard endpoints.
type DashboardRouter struct {
	getAdminDashboard   *dashQuery.GetAdminDashboardHandler
	getTeacherDashboard *dashQuery.GetTeacherDashboardHandler
	listGlobalStudents  *dashQuery.ListGlobalStudentsHandler
	rbacEvaluator       *access.RBACPolicyEvaluator
}

// NewDashboardRouter creates a DashboardRouter.
func NewDashboardRouter(getAdminDashboard *dashQuery.GetAdminDashboardHandler) *DashboardRouter {
	return &DashboardRouter{getAdminDashboard: getAdminDashboard}
}

// WithTeacherHandler attaches the teacher dashboard query handler.
func (r *DashboardRouter) WithTeacherHandler(h *dashQuery.GetTeacherDashboardHandler) *DashboardRouter {
	r.getTeacherDashboard = h
	return r
}

// WithGlobalStudentsHandler attaches the global students telemetry query handler.
func (r *DashboardRouter) WithGlobalStudentsHandler(h *dashQuery.ListGlobalStudentsHandler) *DashboardRouter {
	r.listGlobalStudents = h
	return r
}

// WithRBACEvaluator attaches the dynamic RBAC policy evaluator for directory scoping.
func (r *DashboardRouter) WithRBACEvaluator(eval *access.RBACPolicyEvaluator) *DashboardRouter {
	r.rbacEvaluator = eval
	return r
}

// RegisterRoutes registers dashboard routes on v1.
func (r *DashboardRouter) RegisterRoutes(v1 *echo.Group, authRequired, adminDashboardAccess echo.MiddlewareFunc) {
	v1.GET("/admin/dashboard", r.GetAdminDashboard, authRequired, adminDashboardAccess)
}

// RegisterTeacherRoutes registers teacher dashboard metrics route on v1.
func (r *DashboardRouter) RegisterTeacherRoutes(v1 *echo.Group, authRequired, instructorOrAdmin, globalStudentsAccess echo.MiddlewareFunc) {
	if r.getTeacherDashboard != nil {
		v1.GET("/teacher/dashboard", r.GetTeacherDashboard, authRequired, instructorOrAdmin)
	}
	if r.listGlobalStudents != nil {
		v1.GET("/teacher/global-students", r.ListGlobalStudents, authRequired, globalStudentsAccess)
	}
}

// ListGlobalStudents returns filtered global student telemetry from MySQL.
// @Schema GlobalStudentsResponse {"nullable":true,"properties":{"courses":{"items":{"properties":{"id":{"type":"string"},"title":{"type":"string"}},"title":"GlobalCourseOption","type":"object"},"nullable":true,"type":"array"},"items":{"items":{"$ref":"#/components/schemas/GlobalStudentItem"},"nullable":true,"type":"array"},"total":{"type":"integer"}},"title":"GlobalStudentsResponse","type":"object"}
// @Schema GlobalStudentItem {"properties":{"access_tier":{"type":"string"},"course_id":{"type":"string"},"course_title":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"current_streak_days":{"type":"integer"},"email":{"type":"string"},"id":{"type":"string"},"is_active":{"type":"boolean"},"last_activity_date":{"format":"date-time","nullable":true,"type":"string"},"learning_level":{"type":"string"},"name":{"type":"string"},"progress_percent":{"type":"integer"}},"title":"GlobalStudentItem","type":"object"}
// @Tags Paneles
// @Summary Listar teacher/global-students
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/dashboard/dashboard_router.go:ListGlobalStudents`.
// @ID get_api_v1_teacher_global_students
// @Security BearerAuth
// @Params [{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"offset","in":"query","schema":{"type":"integer"}},{"name":"q","in":"query","schema":{"type":"string"}},{"name":"plan","in":"query","schema":{"type":"string"}},{"name":"level","in":"query","schema":{"type":"string"}},{"name":"course_id","in":"query","schema":{"type":"string"}},{"name":"status","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/GlobalStudentsResponse"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher/global-students [get]
func (r *DashboardRouter) ListGlobalStudents(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)
	role := entities.UserRole(strings.ToLower(strings.TrimSpace(roleStr)))

	eval := r.rbacEvaluator
	if eval == nil {
		eval = access.NewRBACPolicyEvaluator(nil)
	}

	var instructorID string
	if !eval.IsAllowed(c.Request().Context(), role, access.PermStudentsViewDirectory) {
		trimmedID := strings.TrimSpace(userID)
		if role != entities.RoleInstructor || trimmedID == "" {
			return response.Fail(c, http.StatusForbidden, "No tienes permisos para realizar esta acción.")
		}
		instructorID = trimmedID
	}

	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	offset, _ := strconv.Atoi(c.QueryParam("offset"))
	data, err := r.listGlobalStudents.Handle(c.Request().Context(), dashQuery.GlobalStudentFilter{
		InstructorID: instructorID,
		Query:        c.QueryParam("q"),
		Plan:         c.QueryParam("plan"),
		Level:        c.QueryParam("level"),
		CourseID:     c.QueryParam("course_id"),
		Status:       c.QueryParam("status"),
		Limit:        limit,
		Offset:       offset,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar el listado global de estudiantes.", err)
	}
	return c.JSON(http.StatusOK, data)
}

// GetTeacherDashboard returns real-time learning, vault, and revenue KPIs from MySQL.
// @Schema TeacherDashboardResponse {"nullable":true,"properties":{"active_students":{"type":"integer"},"active_subscriptions":{"type":"integer"},"avg_streak_days":{"type":"number"},"generated_at":{"format":"date-time","type":"string"},"official_vault_items":{"type":"integer"},"own_vault_items":{"type":"integer"},"paid_orders":{"type":"integer"},"period":{"type":"string"},"retention_percent":{"type":"number"},"revenue_cents":{"type":"integer"},"total_students":{"type":"integer"},"vault_banks":{"type":"integer"},"vault_items":{"type":"integer"}},"title":"TeacherDashboardResponse","type":"object"}
// @Tags Paneles
// @Summary Consultar teacher/dashboard
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/dashboard/dashboard_router.go:GetTeacherDashboard`.
// @ID get_api_v1_teacher_dashboard
// @Security BearerAuth
// @Params [{"name":"instructor_id","in":"query","schema":{"type":"string"}},{"name":"period","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/TeacherDashboardResponse"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher/dashboard [get]
func (r *DashboardRouter) GetTeacherDashboard(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)
	role := entities.UserRole(strings.ToLower(strings.TrimSpace(roleStr)))

	var scopeInstructorID string
	switch role {
	case entities.RoleAdmin:
		scopeInstructorID = strings.TrimSpace(c.QueryParam("instructor_id"))
	case entities.RoleInstructor:
		scopeInstructorID = strings.TrimSpace(userID)
		if scopeInstructorID == "" {
			return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
		}
	default:
		return response.Fail(c, http.StatusForbidden, "No tienes permisos para realizar esta acción.")
	}

	period := c.QueryParam("period")
	data, err := r.getTeacherDashboard.Handle(c.Request().Context(), scopeInstructorID, period)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar el dashboard docente.", err)
	}
	return c.JSON(http.StatusOK, data)
}

// GetAdminDashboard returns real-time platform metrics and recent activity from MySQL.
// @Schema AdminDashboardResponse {"nullable":true,"properties":{"catalog":{"$ref":"#/components/schemas/DashboardCatalogStats"},"generated_at":{"format":"date-time","type":"string"},"recent_events":{"items":{"properties":{"action":{"type":"string"},"actor":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"id":{"type":"string"},"summary":{"type":"string"}},"title":"DashboardEventItem","type":"object"},"nullable":true,"type":"array"},"users":{"$ref":"#/components/schemas/DashboardUserStats"}},"title":"AdminDashboardResponse","type":"object"}
// @Schema DashboardCatalogStats {"properties":{"approved_teacher_apps":{"type":"integer"},"draft_courses":{"type":"integer"},"in_review_courses":{"type":"integer"},"pending_teacher_apps":{"type":"integer"},"platform_courses":{"type":"integer"},"platform_drafts":{"type":"integer"},"platform_published":{"type":"integer"},"platform_vault_items":{"type":"integer"},"published_courses":{"type":"integer"},"teacher_courses":{"type":"integer"},"teacher_drafts":{"type":"integer"},"teacher_in_review":{"type":"integer"},"teacher_published":{"type":"integer"},"teacher_vault_items":{"type":"integer"},"total_classrooms":{"type":"integer"},"total_courses":{"type":"integer"},"total_games":{"type":"integer"},"total_vault_items":{"type":"integer"}},"title":"DashboardCatalogStats","type":"object"}
// @Schema DashboardUserStats {"properties":{"admins":{"type":"integer"},"course_students":{"type":"integer"},"free_students":{"type":"integer"},"instructors":{"type":"integer"},"moderators":{"type":"integer"},"students":{"type":"integer"},"subscription_students":{"type":"integer"},"total_users":{"type":"integer"}},"title":"DashboardUserStats","type":"object"}
// @Tags Paneles
// @Summary Consultar admin/dashboard
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/dashboard/dashboard_router.go:GetAdminDashboard`.
// @ID get_api_v1_admin_dashboard
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/AdminDashboardResponse"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/dashboard [get]
func (r *DashboardRouter) GetAdminDashboard(c *echo.Context) error {
	data, err := r.getAdminDashboard.Handle(c.Request().Context())
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar el dashboard administrativo.", err)
	}
	return c.JSON(http.StatusOK, data)
}
