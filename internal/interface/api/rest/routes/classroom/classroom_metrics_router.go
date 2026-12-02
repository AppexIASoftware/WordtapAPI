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
