package classroom

import (
	"net/http"

	"github.com/labstack/echo/v5"

	classroomCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/classroom/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type BroadcastRouter struct {
	handler *classroomCmd.BroadcastClassroomHandler
}

func NewBroadcastRouter(handler *classroomCmd.BroadcastClassroomHandler) *BroadcastRouter {
	return &BroadcastRouter{handler: handler}
}

func (r *BroadcastRouter) RegisterRoutes(v1 *echo.Group, authRequired, instructorOrAdmin echo.MiddlewareFunc) {
	group := v1.Group("/teacher/classrooms")
	group.Use(authRequired, instructorOrAdmin)
	group.POST("/:id/broadcast", r.Broadcast)
}

// @Tags Aulas
// @Summary Enviar teacher/classrooms/{id}/broadcast
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/classroom/broadcast_router.go:Broadcast`.
// @ID post_api_v1_teacher_classrooms_id_broadcast
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Request {"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"title":{"type":"string"},"message":{"type":"string"},"action_type":{"type":"string"},"action_payload":{"type":"string"}}}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"nullable":true,"properties":{"classroom_id":{"type":"string"},"devices_count":{"type":"integer"},"recipients_count":{"type":"integer"}},"title":"BroadcastClassroomResult","type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/teacher/classrooms/{id}/broadcast [post]
func (r *BroadcastRouter) Broadcast(c *echo.Context) error {
	teacherID, ok := c.Get("user_id").(string)
	if !ok || teacherID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Autenticación requerida.")
	}

	classroomID := c.Param("id")
	var body struct {
		Title         string `json:"title"`
		Message       string `json:"message"`
		ActionType    string `json:"action_type"`
		ActionPayload string `json:"action_payload"`
	}
	if err := c.Bind(&body); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Datos de entrada inválidos.")
	}

	cmd := classroomCmd.BroadcastClassroomCommand{
		ClassroomID:   classroomID,
		TeacherID:     teacherID,
		Title:         body.Title,
		Message:       body.Message,
		ActionType:    body.ActionType,
		ActionPayload: body.ActionPayload,
	}

	res, err := r.handler.Handle(c.Request().Context(), cmd)
	if err != nil {
		if err == classroomCmd.ErrForbiddenTeacher {
			return response.Fail(c, http.StatusForbidden, err.Error())
		}
		if err == classroomCmd.ErrClassroomNotFound {
			return response.Fail(c, http.StatusNotFound, err.Error())
		}
		return response.Fail(c, http.StatusBadRequest, err.Error())
	}

	return c.JSON(http.StatusOK, res)
}
