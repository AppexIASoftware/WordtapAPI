package classroom

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/classroom/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

// @Schema StudentStumbleForGetTeacherClassroomsByIdStumblesResponse {"properties":{"affected_students":{"type":"integer"},"classroom":{"$ref":"#/components/schemas/ClassroomForGetAdminContentReportsResponseClassroom"},"classroom_id":{"type":"string"},"course_id":{"type":"string"},"course_title":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"fail_rate":{"type":"integer"},"grammar_type":{"type":"string"},"id":{"type":"string"},"item_id":{"type":"string"},"item_kind":{"type":"string"},"notes":{"nullable":true,"type":"string"},"term":{"type":"string"},"total_attempts":{"type":"integer"},"translation":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"StudentStumble","type":"object"}
// @Schema ClassroomForGetAdminContentReportsResponseClassroom {"nullable":true,"properties":{"active_games":{},"assigned_courses":{},"assigned_lessons":{},"auto_reinforce_cooldown_hours":{},"auto_reinforce_enabled":{},"auto_reinforce_game_key":{},"auto_reinforce_last_run_at":{},"auto_reinforce_min_fail":{},"code":{},"course":{},"course_id":{},"created_at":{},"description":{},"enrollments":{},"id":{},"is_active":{},"level":{},"name":{},"stumbles":{},"teacher":{},"teacher_id":{},"updated_at":{},"weekly_goal_words":{}},"title":"ClassroomForGetAdminContentReportsResponseClassroom","type":"object"}
// @Tags Aulas
// @Summary Consultar teacher/classrooms/{id}/stumbles
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/classroom/classroom_metrics_router.go:GetClassroomStumbles`.
// @ID get_api_v1_teacher_classrooms_id_stumbles
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}},{"name":"min_fail","in":"query","schema":{"type":"integer"}},{"name":"course_id","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"items":{"$ref":"#/components/schemas/StudentStumbleForGetTeacherClassroomsByIdStumblesResponse"},"nullable":true,"type":"array"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher/classrooms/{id}/stumbles [get]
func (r *ClassroomRouter) GetClassroomStumbles(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || strings.TrimSpace(userID) == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	roleStr, _ := c.Get("user_role").(string)

	classroomID := c.Param("id")
	if classroomID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador del aula.")
	}

	var minFail *int
	if raw := strings.TrimSpace(c.QueryParam("min_fail")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= -1 && parsed <= 100 {
			minFail = &parsed
		}
	}

	stumbles, err := r.getStumbleListHandler.Handle(c.Request().Context(), queries.GetStumbleListQuery{
		ClassroomID:   classroomID,
		RequesterID:   userID,
		RequesterRole: entities.UserRole(strings.ToLower(strings.TrimSpace(roleStr))),
		CourseID:      strings.TrimSpace(c.QueryParam("course_id")),
		MinFailRate:   minFail,
	})
	if err != nil {
		if errors.Is(err, queries.ErrClassroomNotFound) {
			return response.Fail(c, http.StatusNotFound, err.Error())
		}
		if errors.Is(err, queries.ErrClassroomForbidden) {
			return response.Fail(c, http.StatusForbidden, err.Error())
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar la lista de tropiezos.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    stumbles,
	})
}
