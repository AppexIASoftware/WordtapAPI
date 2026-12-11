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
