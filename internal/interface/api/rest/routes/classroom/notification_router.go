package classroom

import (
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/classroom/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type NotificationRouter struct {
	handler *queries.ListClassroomNotificationsHandler
}

func NewNotificationRouter(handler *queries.ListClassroomNotificationsHandler) *NotificationRouter {
	return &NotificationRouter{handler: handler}
}

func (r *NotificationRouter) RegisterRoutes(v1 *echo.Group, authRequired, instructorOrAdmin echo.MiddlewareFunc) {
	group := v1.Group("/teacher/classrooms")
	group.Use(authRequired, instructorOrAdmin)
	group.GET("/:id/notifications", r.List)
}

// @Schema AdminNotificationsResponse {"properties":{"notifications":{"items":{"$ref":"#/components/schemas/ClassroomNotification"},"nullable":true,"type":"array"},"pagination":{"properties":{"limit":{"type":"integer"},"offset":{"type":"integer"},"total":{"type":"integer"}},"type":"object"}},"type":"object"}
// @Schema ClassroomNotification {"properties":{"action_type":{"type":"string"},"classroom":{"$ref":"#/components/schemas/ClassroomForGetAdminContentReportsResponseClassroom"},"classroom_id":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"id":{"type":"string"},"message":{"type":"string"},"read_count":{"type":"integer"},"recipient_count":{"type":"integer"},"sent_at":{"format":"date-time","type":"string"},"status":{"type":"string"},"target_course":{"$ref":"#/components/schemas/CourseForPostClassroomsJoinResponseClassroomCourse"},"target_course_id":{"nullable":true,"type":"string"},"target_lesson":{"$ref":"#/components/schemas/LessonForGetAdminContentReportsResponseLesson"},"target_lesson_id":{"nullable":true,"type":"string"},"teacher":{"$ref":"#/components/schemas/TeacherVaultAuthor"},"teacher_id":{"type":"string"},"title":{"type":"string"}},"title":"ClassroomNotification","type":"object"}
// @Schema CourseForPostClassroomsJoinResponseClassroomCourse {"nullable":true,"properties":{"access_tier":{},"author":{},"category":{},"category_id":{},"cover_image_url":{},"created_at":{},"created_by":{},"currency":{},"description":{},"has_pending_draft":{},"id":{},"lessons":{},"level":{},"origin_course_id":{},"owner_type":{},"price_cents":{},"slug":{},"sort_order":{},"source_lang":{},"status":{},"target_lang":{},"title":{},"updated_at":{}},"title":"CourseForPostClassroomsJoinResponseClassroomCourse","type":"object"}
// @Tags Aulas
// @Summary Listar teacher/classrooms/{id}/notifications
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/classroom/notification_router.go:List`.
// @ID get_api_v1_teacher_classrooms_id_notifications
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}},{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"offset","in":"query","schema":{"type":"integer"}},{"name":"status","in":"query","schema":{"type":"string"}},{"name":"date_from","in":"query","schema":{"type":"string"}},{"name":"date_to","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/AdminNotificationsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/teacher/classrooms/{id}/notifications [get]
func (r *NotificationRouter) List(c *echo.Context) error {
	teacherID, ok := c.Get("user_id").(string)
	if !ok || teacherID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Autenticación requerida.")
	}

	classroomID := c.Param("id")
	if classroomID == "" {
		return response.Fail(c, http.StatusBadRequest, "ID de aula requerido.")
	}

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
		Scope:       queries.NotificationScopeTeacher,
		ClassroomID: classroomID,
		TeacherID:   teacherID,
		Limit:       limit,
		Offset:      offset,
		Status:      statusEnum,
		DateFrom:    dateFrom,
		DateTo:      dateTo,
	}

	result, err := r.handler.Handle(c.Request().Context(), query)
	if err != nil {
		if err.Error() == "aula no encontrada" {
			return response.Fail(c, http.StatusNotFound, err.Error())
		}
		if err.Error() == "no tienes permisos para ver el historial de esta aula" {
			return response.Fail(c, http.StatusForbidden, err.Error())
		}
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