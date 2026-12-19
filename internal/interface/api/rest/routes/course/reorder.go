package course

import (
	"net/http"

	"github.com/labstack/echo/v5"

	courseCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type ReorderCoursesRequest struct {
	Items []courseCmd.ReorderCourseItem `json:"items"`
}

// ReorderCourses handles POST /api/v1/admin/courses/reorder.
// @Schema PostAdminGamesReorderRequest {"type":"object","properties":{"items":{"type":"array","items":{"type":"object","properties":{"id":{"type":"string"},"sort_order":{"type":"integer"}}}}}}
// @Tags Cursos y revisión
// @Summary Reordenar admin/courses/reorder
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/course/reorder.go:ReorderCourses`.
// @ID post_api_v1_admin_courses_reorder
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostAdminGamesReorderRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"status":{"type":"string"},"updated":{"type":"integer"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/courses/reorder [post]
// @Tags Cursos y revisión
// @Summary Reordenar teacher/courses/reorder
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/course/reorder.go:ReorderCourses`.
// @ID post_api_v1_teacher_courses_reorder
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostAdminGamesReorderRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"status":{"type":"string"},"updated":{"type":"integer"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher/courses/reorder [post]
func (r *CourseRouter) ReorderCourses(c *echo.Context) error {
	if r.reorderCoursesHandler == nil {
		return response.Fail(c, http.StatusInternalServerError, "No se pudo reordenar el catálogo.")
	}

	userID, role := requesterFromContext(c)
	var req ReorderCoursesRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	updated, err := r.reorderCoursesHandler.Handle(c.Request().Context(), courseCmd.ReorderCoursesCommand{
		Items:         req.Items,
		RequesterID:   userID,
		RequesterRole: role,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo reordenar el catálogo.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"status":  "reordered",
		"updated": updated,
	})
}
