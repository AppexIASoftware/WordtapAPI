package classroom

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type classroomStruggleTargeter interface {
	FindStrugglingStudentIDs(ctx context.Context, classroom *entities.Classroom, studentIDs []string, terms []notificationdispatch.ReinforceTermInput) ([]string, error)
}

// ReinforcementRouter exposes teacher classroom SM-2 reinforcement dispatch endpoints.
type ReinforcementRouter struct {
	classroomRepo    domainRepo.ClassroomRepository
	reinforceHandler *notificationdispatch.ReinforceStudentTermsHandler
}

// NewReinforcementRouter builds a ReinforcementRouter.
func NewReinforcementRouter(
	classroomRepo domainRepo.ClassroomRepository,
	reinforceHandler *notificationdispatch.ReinforceStudentTermsHandler,
) *ReinforcementRouter {
	return &ReinforcementRouter{
		classroomRepo:    classroomRepo,
		reinforceHandler: reinforceHandler,
	}
}

// RegisterRoutes mounts classroom reinforcement routes under /api/v1/teacher/classrooms.
func (r *ReinforcementRouter) RegisterRoutes(v1 *echo.Group, authRequired, canBroadcastClassroom echo.MiddlewareFunc) {
	group := v1.Group("/teacher/classrooms")
	group.Use(authRequired, canBroadcastClassroom)
	group.POST("/:id/reinforce", r.ReinforceClassroom)
}

type reinforceClassroomRequest struct {
	Terms   []notificationdispatch.ReinforceTermInput `json:"terms"`
	Target  string                                    `json:"target"`
	GameKey string                                    `json:"game_key"`
	Title   string                                    `json:"title"`
	Message string                                    `json:"message"`
}

// ReinforceClassroom handles POST /api/v1/teacher/classrooms/:id/reinforce.
// @Schema ReinforceStudentTermsResult {"nullable":true,"properties":{"devices_notified":{"type":"integer"},"students_affected":{"type":"integer"},"students_skipped":{"type":"integer"},"terms_scheduled":{"type":"integer"}},"title":"ReinforceStudentTermsResult","type":"object"}
// @Schema PostTeacherClassroomsByIdReinforceRequest {"type":"object","properties":{"terms":{"type":"array","items":{"type":"object","properties":{"item_id":{"type":"string"},"item_kind":{"type":"string"},"term":{"type":"string"}}}},"target":{"type":"string"},"game_key":{"type":"string"},"title":{"type":"string"},"message":{"type":"string"}}}
// @Tags Aulas
// @Summary Enviar refuerzo teacher/classrooms/{id}/reinforce
// @Description Acceso: sesión Bearer requerida. Requiere permiso de difusión en el aula. Implementación: `internal/interface/api/rest/routes/classroom/reinforcement_router.go:ReinforceClassroom`.
// @ID post_api_v1_teacher_classrooms_id_reinforce
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostTeacherClassroomsByIdReinforceRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/ReinforceStudentTermsResult"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher/classrooms/{id}/reinforce [post]
func (r *ReinforcementRouter) ReinforceClassroom(c *echo.Context) error {
	teacherID, _ := c.Get("user_id").(string)
	role, _ := c.Get("user_role").(string)
	classroomID := strings.TrimSpace(c.Param("id"))
	if classroomID == "" {
		return response.Fail(c, http.StatusBadRequest, "Identificador de aula requerido.")
	}

	cls, err := r.classroomRepo.FindByID(c.Request().Context(), classroomID)
	if err != nil || cls == nil {
		return response.Fail(c, http.StatusNotFound, "Aula no encontrada.")
	}
	if strings.ToLower(strings.TrimSpace(role)) != "admin" && cls.TeacherID != strings.TrimSpace(teacherID) {
		return response.Fail(c, http.StatusForbidden, "No tienes permisos para enviar refuerzos a esta aula.")
	}

	var req reinforceClassroomRequest
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Formato de solicitud inválido.")
	}

	enrollments, err := r.classroomRepo.ListEnrollments(c.Request().Context(), classroomID)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron listar los estudiantes del aula.", err)
	}
	studentIDs := make([]string, 0, len(enrollments))
	for _, en := range enrollments {
		if strings.TrimSpace(en.StudentID) != "" {
			studentIDs = append(studentIDs, en.StudentID)
		}
	}
	if len(studentIDs) == 0 {
		return response.Fail(c, http.StatusBadRequest, "El aula no tiene estudiantes inscritos todavía.")
	}

	if strings.EqualFold(strings.TrimSpace(req.Target), "struggling") {
		if finder, ok := r.classroomRepo.(classroomStruggleTargeter); ok {
			filtered, filterErr := finder.FindStrugglingStudentIDs(c.Request().Context(), cls, studentIDs, req.Terms)
			if filterErr != nil {
				return response.Error(c, http.StatusInternalServerError, "No se pudieron filtrar los alumnos con fallos pendientes.", filterErr)
			}
			studentIDs = filtered
			if len(studentIDs) == 0 {
				return response.Fail(c, http.StatusBadRequest, "Ningún estudiante presenta fallos pendientes o baja precisión en los términos seleccionados.")
			}
		}
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = fmt.Sprintf("Refuerzo Express — %s", cls.Name)
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		message = fmt.Sprintf("Tu docente programó %d término(s) clave para repasar hoy.", len(req.Terms))
	}

	actionURL := notificationdispatch.BuildDailyReviewActionURL(req.GameKey)

	res, err := r.reinforceHandler.Handle(c.Request().Context(), notificationdispatch.ReinforceStudentTermsCommand{
		StudentIDs:   studentIDs,
		Terms:        req.Terms,
		Title:        title,
		Message:      message,
		ActionURL:    actionURL,
		Personalized: true,
	})
	if err != nil {
		return response.Fail(c, http.StatusBadRequest, err.Error())
	}
	return c.JSON(http.StatusOK, res)
}
