package user

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	userCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/user/commands"
	userQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/user/queries"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/auditlog"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

// AdminStudentsRouter exposes admin supervision endpoints for student accounts.
type AdminStudentsRouter struct {
	detailHandler *userQuery.GetStudentDetailHandler
	statusHandler *userCmd.UpdateStudentStatusHandler
	auditRepo     domainRepo.AuditRepository
}

// NewAdminStudentsRouter creates an AdminStudentsRouter.
func NewAdminStudentsRouter(
	detailHandler *userQuery.GetStudentDetailHandler,
	statusHandler *userCmd.UpdateStudentStatusHandler,
) *AdminStudentsRouter {
	return &AdminStudentsRouter{
		detailHandler: detailHandler,
		statusHandler: statusHandler,
	}
}

// WithAuditRepo attaches an optional AuditRepository for student status mutations.
func (r *AdminStudentsRouter) WithAuditRepo(repo domainRepo.AuditRepository) *AdminStudentsRouter {
	r.auditRepo = repo
	return r
}

// RegisterRoutes mounts admin student endpoints under /api/v1/admin/students.
func (r *AdminStudentsRouter) RegisterRoutes(
	v1 *echo.Group,
	authRequired echo.MiddlewareFunc,
	canViewStudents echo.MiddlewareFunc,
	canManageStatus echo.MiddlewareFunc,
) {
	group := v1.Group("/admin/students")
	group.Use(authRequired)
	group.GET("/:id", r.GetDetail, canViewStudents)
	group.PATCH("/:id/status", r.UpdateStatus, canManageStatus)
}

type updateStudentStatusRequest struct {
	IsActive bool `json:"is_active"`
}

// GetDetail handles GET /api/v1/admin/students/:id.
// @Schema AdminStudentDetail {"nullable":true,"properties":{"access_tier":{"type":"string"},"accuracy_percent":{"type":"number"},"classrooms":{"items":{"properties":{"classroom_id":{"type":"string"},"classroom_name":{"type":"string"},"enrolled_at":{"format":"date-time","type":"string"},"teacher_name":{"type":"string"}},"title":"AdminStudentClassroom","type":"object"},"nullable":true,"type":"array"},"courses":{"items":{"$ref":"#/components/schemas/AdminStudentCourseProgress"},"nullable":true,"type":"array"},"created_at":{"format":"date-time","type":"string"},"current_streak_days":{"type":"integer"},"email":{"type":"string"},"games_completed":{"type":"integer"},"id":{"type":"string"},"is_active":{"type":"boolean"},"last_activity_date":{"format":"date-time","nullable":true,"type":"string"},"learning_level":{"type":"string"},"lessons_completed":{"type":"integer"},"lives_remaining":{"type":"integer"},"longest_streak_days":{"type":"integer"},"name":{"type":"string"},"notifications_sent_count":{"type":"integer"},"push_devices_count":{"type":"integer"},"sm2_summary":{"$ref":"#/components/schemas/AdminStudentSM2Summary"},"total_points":{"type":"integer"},"total_stars":{"type":"integer"},"words_learned":{"type":"integer"}},"title":"AdminStudentDetail","type":"object"}
// @Schema AdminStudentCourseProgress {"properties":{"completed_lessons":{"type":"integer"},"course_id":{"type":"string"},"course_title":{"type":"string"},"last_activity_at":{"format":"date-time","nullable":true,"type":"string"},"progress_percent":{"type":"integer"},"total_lessons":{"type":"integer"}},"title":"AdminStudentCourseProgress","type":"object"}
// @Schema AdminStudentSM2Summary {"properties":{"accuracy_percent":{"type":"integer"},"due_count":{"type":"integer"},"mastered_count":{"type":"integer"},"total_tracked":{"type":"integer"},"weak_terms":{"items":{"properties":{"ease_factor":{},"fail_rate_percent":{},"interval_days":{},"is_difficult":{},"item_id":{},"item_kind":{},"last_reviewed_at":{},"next_review_date":{},"repetition_number":{},"term":{},"times_correct":{},"times_seen":{},"translation":{}},"title":"AdminStudentWeakTerm","type":"object"},"nullable":true,"type":"array"}},"title":"AdminStudentSM2Summary","type":"object"}
// @Tags Usuarios y estudiantes
// @Summary Consultar admin/students/{id}
// @Description Acceso: sesión Bearer requerida. Requiere permiso para consultar estudiantes. Implementación: `internal/interface/api/rest/routes/user/students_router.go:GetDetail`.
// @ID get_api_v1_admin_students_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/AdminStudentDetail"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/students/{id} [get]
func (r *AdminStudentsRouter) GetDetail(c *echo.Context) error {
	detail, err := r.detailHandler.Handle(c.Request().Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, domainRepo.ErrStudentNotFound) {
			return response.Error(c, http.StatusNotFound, "Estudiante no encontrado.", err)
		}
		if errors.Is(err, userQuery.ErrInvalidStudentID) {
			return response.Error(c, http.StatusBadRequest, "Identificador de estudiante inválido.", err)
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo consultar el detalle del estudiante.", err)
	}
	return c.JSON(http.StatusOK, detail)
}

// UpdateStatus handles PATCH /api/v1/admin/students/:id/status.
// @Schema AdminStudentStatusResult {"nullable":true,"properties":{"email":{"type":"string"},"id":{"type":"string"},"is_active":{"type":"boolean"},"name":{"type":"string"}},"title":"AdminStudentStatusResult","type":"object"}
// @Tags Usuarios y estudiantes
// @Summary Actualizar admin/students/{id}/status
// @Description Acceso: sesión Bearer requerida. Requiere permiso para gestionar el estado del estudiante. Implementación: `internal/interface/api/rest/routes/user/students_router.go:UpdateStatus`.
// @ID patch_api_v1_admin_students_id_status
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @RequestDTO updateStudentStatusRequest required
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/AdminStudentStatusResult"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/students/{id}/status [patch]
func (r *AdminStudentsRouter) UpdateStatus(c *echo.Context) error {
	var req updateStudentStatusRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	result, err := r.statusHandler.Handle(c.Request().Context(), userCmd.UpdateStudentStatusCommand{
		StudentID: c.Param("id"),
		IsActive:  req.IsActive,
	})
	if err != nil {
		if errors.Is(err, domainRepo.ErrStudentNotFound) {
			return response.Error(c, http.StatusNotFound, "Estudiante no encontrado.", err)
		}
		if errors.Is(err, userCmd.ErrStudentIDRequired) {
			return response.Error(c, http.StatusBadRequest, "Identificador de estudiante inválido.", err)
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo actualizar el estado del estudiante.", err)
	}

	action := "student.suspended"
	summary := "suspendido"
	if result.IsActive {
		action = "student.reactivated"
		summary = "reactivado"
	}
	auditlog.Record(c, r.auditRepo, action, "user", result.ID, map[string]any{
		"email":   result.Email,
		"summary": "Estudiante " + summary + " desde el directorio admin",
	})

	return c.JSON(http.StatusOK, result)
}
