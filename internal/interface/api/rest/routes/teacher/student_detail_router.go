package teacher

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	infraRepo "github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

// StudentDetailRouter exposes classroom-scoped student diagnostics and reinforcement for teachers.
type StudentDetailRouter struct {
	teacherStudentRepo domainRepo.TeacherStudentRepository
	diagRepo           domainRepo.AdminDiagnosticsRepository
	reinforceHandler   *notificationdispatch.ReinforceStudentTermsHandler
}

// NewStudentDetailRouter constructs a StudentDetailRouter.
func NewStudentDetailRouter(
	teacherStudentRepo domainRepo.TeacherStudentRepository,
	diagRepo domainRepo.AdminDiagnosticsRepository,
	reinforceHandler *notificationdispatch.ReinforceStudentTermsHandler,
) *StudentDetailRouter {
	return &StudentDetailRouter{
		teacherStudentRepo: teacherStudentRepo,
		diagRepo:           diagRepo,
		reinforceHandler:   reinforceHandler,
	}
}

// RegisterRoutes mounts teacher-scoped student detail routes under /api/v1/teacher/students.
func (r *StudentDetailRouter) RegisterRoutes(
	v1 *echo.Group,
	authRequired echo.MiddlewareFunc,
	instructorOrAdmin echo.MiddlewareFunc,
	canBroadcastClassroom echo.MiddlewareFunc,
) {
	group := v1.Group("/teacher/students")
	group.Use(authRequired, instructorOrAdmin)
	group.GET("/:id", r.GetDetail)
	group.GET("/:id/vocabulary", r.ListVocabulary)
	group.POST("/:id/reinforce", r.ReinforceStudent, canBroadcastClassroom)
}

func (r *StudentDetailRouter) ensureAccess(c *echo.Context, studentID string) (bool, error) {
	teacherID, _ := c.Get("user_id").(string)
	if strings.TrimSpace(teacherID) == "" {
		return false, response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	ok, err := r.teacherStudentRepo.HasStudent(c.Request().Context(), teacherID, studentID)
	if err != nil {
		return false, response.Error(c, http.StatusInternalServerError, "No se pudo verificar el acceso al estudiante.", err)
	}
	if !ok {
		return false, response.Fail(c, http.StatusForbidden, "Este estudiante no pertenece a ninguna de tus aulas.")
	}
	return true, nil
}

// GetDetail handles GET /api/v1/teacher/students/:id.
// @Tags Docencia
// @Summary Consultar teacher/students/{id}
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/teacher/student_detail_router.go:GetDetail`.
// @ID get_api_v1_teacher_students_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/AdminStudentDetail"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher/students/{id} [get]
func (r *StudentDetailRouter) GetDetail(c *echo.Context) error {
	teacherID, _ := c.Get("user_id").(string)
	studentID := strings.TrimSpace(c.Param("id"))
	if studentID == "" {
		return response.Fail(c, http.StatusBadRequest, "Identificador de estudiante inválido.")
	}

	detail, err := r.teacherStudentRepo.GetScopedDetail(c.Request().Context(), teacherID, studentID)
	if err != nil {
		if errors.Is(err, infraRepo.ErrTeacherStudentForbidden) {
			return response.Fail(c, http.StatusForbidden, err.Error())
		}
		if errors.Is(err, domainRepo.ErrStudentNotFound) {
			return response.Error(c, http.StatusNotFound, "Estudiante no encontrado.", err)
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo consultar el detalle del estudiante.", err)
	}
	return c.JSON(http.StatusOK, detail)
}

type scopedVocabularyReader interface {
	ListScopedVocabulary(ctx context.Context, teacherID, studentID, courseID string, filter domainRepo.VocabularyFilterType, search string, limit, offset int) ([]domainRepo.AdminStudentVocabularyItem, int64, []infraRepo.TeacherCourseOption, error)
}

// ListVocabulary handles GET /api/v1/teacher/students/:id/vocabulary.
// @Tags Docencia
// @Summary Listar teacher/students/{id}/vocabulary
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/teacher/student_detail_router.go:ListVocabulary`.
// @ID get_api_v1_teacher_students_id_vocabulary
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}},{"name":"filter","in":"query","schema":{"type":"string"}},{"name":"q","in":"query","schema":{"type":"string"}},{"name":"limit","in":"query","schema":{"type":"string"}},{"name":"offset","in":"query","schema":{"type":"string"}},{"name":"course_id","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"additionalProperties":{},"nullable":true,"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher/students/{id}/vocabulary [get]
func (r *StudentDetailRouter) ListVocabulary(c *echo.Context) error {
	teacherID, _ := c.Get("user_id").(string)
	studentID := strings.TrimSpace(c.Param("id"))
	if studentID == "" {
		return response.Fail(c, http.StatusBadRequest, "Identificador de estudiante inválido.")
	}

	ok, errResp := r.ensureAccess(c, studentID)
	if !ok {
		return errResp
	}

	q := domainRepo.ParseStudentVocabularyQuery(
		c.QueryParam("filter"),
		c.QueryParam("q"),
		c.QueryParam("limit"),
		c.QueryParam("offset"),
	)
	courseID := strings.TrimSpace(c.QueryParam("course_id"))

	var (
		items   []domainRepo.AdminStudentVocabularyItem
		total   int64
		courses []infraRepo.TeacherCourseOption
		err     error
	)
	if scoped, isScoped := r.teacherStudentRepo.(scopedVocabularyReader); isScoped {
		items, total, courses, err = scoped.ListScopedVocabulary(c.Request().Context(), teacherID, studentID, courseID, q.Filter, q.Search, q.Limit, q.Offset)
	} else {
		items, total, err = r.diagRepo.ListStudentVocabulary(c.Request().Context(), studentID, q.Filter, q.Search, q.Limit, q.Offset)
	}
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo consultar el vocabulario.", err)
	}
	res := map[string]any{
		"items":  items,
		"total":  total,
		"limit":  q.Limit,
		"offset": q.Offset,
	}
	if courses != nil {
		res["courses"] = courses
	}
	return c.JSON(http.StatusOK, res)
}

type reinforceTeacherStudentRequest struct {
	Terms   []notificationdispatch.ReinforceTermInput `json:"terms"`
	GameKey string                                    `json:"game_key"`
	Title   string                                    `json:"title"`
	Message string                                    `json:"message"`
}

// ReinforceStudent handles POST /api/v1/teacher/students/:id/reinforce.
// @Schema PostAdminStudentsByIdReinforceRequest {"type":"object","properties":{"terms":{"type":"array","items":{"type":"object","properties":{"item_id":{"type":"string"},"item_kind":{"type":"string"},"term":{"type":"string"}}}},"game_key":{"type":"string"},"title":{"type":"string"},"message":{"type":"string"}}}
// @Tags Docencia
// @Summary Enviar refuerzo teacher/students/{id}/reinforce
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Requiere permiso de difusión en el aula. Implementación: `internal/interface/api/rest/routes/teacher/student_detail_router.go:ReinforceStudent`.
// @ID post_api_v1_teacher_students_id_reinforce
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostAdminStudentsByIdReinforceRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/ReinforceStudentTermsResult"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/teacher/students/{id}/reinforce [post]
func (r *StudentDetailRouter) ReinforceStudent(c *echo.Context) error {
	studentID := strings.TrimSpace(c.Param("id"))
	if studentID == "" {
		return response.Fail(c, http.StatusBadRequest, "Identificador de estudiante inválido.")
	}

	ok, errResp := r.ensureAccess(c, studentID)
	if !ok {
		return errResp
	}

	var req reinforceTeacherStudentRequest
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Datos de refuerzo inválidos.")
	}

	res, err := r.reinforceHandler.Handle(c.Request().Context(), notificationdispatch.ReinforceStudentTermsCommand{
		StudentIDs:   []string{studentID},
		Terms:        req.Terms,
		Title:        req.Title,
		Message:      req.Message,
		ActionURL:    notificationdispatch.BuildDailyReviewActionURL(req.GameKey),
		Personalized: true,
	})
	if err != nil {
		return response.Fail(c, http.StatusBadRequest, err.Error())
	}
	return c.JSON(http.StatusOK, res)
}
