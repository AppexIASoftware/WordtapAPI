package classroom

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/classroom/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/classroom/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type ClassroomRouter struct {
	createClassroomHandler *commands.CreateClassroomHandler
	updateClassroomHandler *commands.UpdateClassroomHandler
	enrollStudentHandler   *commands.EnrollStudentHandler
	listClassroomsHandler  *queries.ListTeacherClassroomsHandler
	getStumbleListHandler  *queries.GetStumbleListHandler
}

func NewClassroomRouter(
	createClassroomHandler *commands.CreateClassroomHandler,
	updateClassroomHandler *commands.UpdateClassroomHandler,
	enrollStudentHandler *commands.EnrollStudentHandler,
	listClassroomsHandler *queries.ListTeacherClassroomsHandler,
	getStumbleListHandler *queries.GetStumbleListHandler,
) *ClassroomRouter {
	return &ClassroomRouter{
		createClassroomHandler: createClassroomHandler,
		updateClassroomHandler: updateClassroomHandler,
		enrollStudentHandler:   enrollStudentHandler,
		listClassroomsHandler:  listClassroomsHandler,
		getStumbleListHandler:  getStumbleListHandler,
	}
}

func (r *ClassroomRouter) RegisterRoutes(
	v1 *echo.Group,
	authRequired echo.MiddlewareFunc,
	instructorOrAdmin echo.MiddlewareFunc,
) {
	// Teacher classroom management routes
	teacherGroup := v1.Group("/teacher/classrooms")
	teacherGroup.Use(authRequired, instructorOrAdmin)
	teacherGroup.POST("", r.CreateClassroom)
	teacherGroup.PUT("/:id", r.UpdateClassroom)
	teacherGroup.GET("", r.ListTeacherClassrooms)
	teacherGroup.GET("/:id/stumbles", r.GetClassroomStumbles)
}

// @Schema PostTeacherClassroomsRequest {"type":"object","properties":{"name":{"type":"string"},"level":{"type":"string"},"course_id":{"type":"string","nullable":true},"course_ids":{"type":"array","items":{"type":"string"}},"lesson_ids":{"type":"array","items":{"type":"string"}},"game_ids":{"type":"array","items":{"type":"string"}},"weekly_goal_words":{"type":"integer"},"description":{"type":"string","nullable":true},"auto_reinforce_enabled":{"type":"boolean","nullable":true},"auto_reinforce_min_fail":{"type":"integer","nullable":true},"auto_reinforce_cooldown_hours":{"type":"integer","nullable":true},"auto_reinforce_game_key":{"type":"string","nullable":true}}}
// @Tags Aulas
// @Summary Crear teacher/classrooms
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/classroom/classroom_router.go:CreateClassroom`.
// @ID post_api_v1_teacher_classrooms
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostTeacherClassroomsRequest"}}}}
// @Responses {"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"properties":{"data":{"additionalProperties":{},"nullable":true,"type":"object"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/teacher/classrooms [post]
func (r *ClassroomRouter) CreateClassroom(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	var req CreateClassroomRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	cmd := commands.CreateClassroomCommand{
		TeacherID:              userID,
		Name:                   req.Name,
		Level:                  req.Level,
		CourseID:               req.CourseID,
		CourseIDs:              req.CourseIDs,
		LessonIDs:              req.LessonIDs,
		GameIDs:                req.GameIDs,
		WeeklyGoalWords:        req.WeeklyGoalWords,
		Description:            req.Description,
		AutoReinforceEnabled:   req.AutoReinforceEnabled,
		AutoReinforceMinFail:   req.AutoReinforceMinFail,
		AutoReinforceCooldownH: req.AutoReinforceCooldownH,
		AutoReinforceGameKey:   req.AutoReinforceGameKey,
	}

	classroom, err := r.createClassroomHandler.Handle(c.Request().Context(), cmd)
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo crear el aula.", err)
	}

	return c.JSON(http.StatusCreated, map[string]any{
		"success": true,
		"data":    formatClassroomDTO(classroom),
	})
}

// @Tags Aulas
// @Summary Actualizar teacher/classrooms/{id}
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/classroom/classroom_router.go:UpdateClassroom`.
// @ID put_api_v1_teacher_classrooms_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostTeacherClassroomsRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"additionalProperties":{},"nullable":true,"type":"object"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/teacher/classrooms/{id} [put]
func (r *ClassroomRouter) UpdateClassroom(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	classroomID := c.Param("id")
	if classroomID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador del aula.")
	}

	var req UpdateClassroomRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	cmd := commands.UpdateClassroomCommand{
		ClassroomID:            classroomID,
		TeacherID:              userID,
		Name:                   req.Name,
		Level:                  req.Level,
		CourseID:               req.CourseID,
		CourseIDs:              req.CourseIDs,
		LessonIDs:              req.LessonIDs,
		GameIDs:                req.GameIDs,
		WeeklyGoalWords:        req.WeeklyGoalWords,
		Description:            req.Description,
		AutoReinforceEnabled:   req.AutoReinforceEnabled,
		AutoReinforceMinFail:   req.AutoReinforceMinFail,
		AutoReinforceCooldownH: req.AutoReinforceCooldownH,
		AutoReinforceGameKey:   req.AutoReinforceGameKey,
	}

	classroom, err := r.updateClassroomHandler.Handle(c.Request().Context(), cmd)
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo actualizar el aula.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    formatClassroomDTO(classroom),
	})
}

// @Tags Aulas
// @Summary Listar teacher/classrooms
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/classroom/classroom_router.go:ListTeacherClassrooms`.
// @ID get_api_v1_teacher_classrooms
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"items":{"additionalProperties":{},"nullable":true,"type":"object"},"nullable":true,"type":"array"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher/classrooms [get]
func (r *ClassroomRouter) ListTeacherClassrooms(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	classrooms, err := r.listClassroomsHandler.Handle(c.Request().Context(), queries.ListTeacherClassroomsQuery{
		TeacherID: userID,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar las aulas.", err)
	}

	payload := make([]map[string]any, 0, len(classrooms))
	for _, cls := range classrooms {
		payload = append(payload, formatClassroomListDTO(&cls))
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    payload,
	})
}
