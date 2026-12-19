package notification

import (
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/classroom/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type ClassroomNotificationRouter struct {
	handler *queries.ListClassroomNotificationsHandler
}

func NewClassroomNotificationRouter(handler *queries.ListClassroomNotificationsHandler) *ClassroomNotificationRouter {
	return &ClassroomNotificationRouter{handler: handler}
}

func (r *ClassroomNotificationRouter) RegisterRoutes(v1 *echo.Group, authRequired, adminOrModerator echo.MiddlewareFunc) {
	group := v1.Group("/admin/notifications")
	group.Use(authRequired, adminOrModerator)
	group.GET("", r.List)
}

// @Tags Notificaciones
// @Summary Listar admin/notifications
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/notification/classroom_notification_router.go:List`.
// @ID get_api_v1_admin_notifications
// @Security BearerAuth
// @Params [{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"offset","in":"query","schema":{"type":"integer"}},{"name":"classroom_id","in":"query","schema":{"type":"string"}},{"name":"teacher_id","in":"query","schema":{"type":"string"}},{"name":"course_id","in":"query","schema":{"type":"string"}},{"name":"lesson_id","in":"query","schema":{"type":"string"}},{"name":"status","in":"query","schema":{"type":"string"}},{"name":"date_from","in":"query","schema":{"type":"string"}},{"name":"date_to","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/AdminNotificationsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/admin/notifications [get]
func (r *ClassroomNotificationRouter) List(c *echo.Context) error {
	// Pagination parameters
	limit := 20
	offset := 0
	if l := c.QueryParam("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	if o := c.QueryParam("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Optional query filters
	var classroomID, teacherID, courseID, lessonID string
	if v := c.QueryParam("classroom_id"); v != "" {
		classroomID = v
	}
	if v := c.QueryParam("teacher_id"); v != "" {
		teacherID = v
	}
	if v := c.QueryParam("course_id"); v != "" {
		courseID = v
	}
	if v := c.QueryParam("lesson_id"); v != "" {
		lessonID = v
	}

	var statusEnum *entities.ClassroomNotificationStatus
	if s := c.QueryParam("status"); s != "" {
		status := entities.ClassroomNotificationStatus(s)
		statusEnum = &status
	}

	var dateFrom *time.Time
	if df := c.QueryParam("date_from"); df != "" {
		if parsed, err := time.Parse(time.RFC3339, df); err == nil {
			dateFrom = &parsed
		}
	}
	var dateTo *time.Time
	if dt := c.QueryParam("date_to"); dt != "" {
		if parsed, err := time.Parse(time.RFC3339, dt); err == nil {
			dateTo = &parsed
		}
	}

	query := queries.ListClassroomNotificationsQuery{
		Scope:       queries.NotificationScopeAdmin,
		ClassroomID: classroomID,
		TeacherID:   teacherID,
		CourseID:    courseID,
		LessonID:    lessonID,
		Limit:       limit,
		Offset:      offset,
		Status:      statusEnum,
		DateFrom:    dateFrom,
		DateTo:      dateTo,
	}

	result, err := r.handler.Handle(c.Request().Context(), query)
	if err != nil {
		return response.Fail(c, http.StatusBadRequest, err.Error())
	}

	return c.JSON(http.StatusOK, map[string]any{
		"notifications": result.Notifications,
		"pagination": map[string]any{
			"total":  result.Total,
			"limit":  result.Limit,
			"offset": result.Offset,
		},
	})
}