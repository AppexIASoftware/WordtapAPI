package teacher

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

const (
	defaultEaseFactor  = 2.5
	defaultQuality     = 4
	defaultRepetitions = 3
)

type ReviewCalibrationPayload struct {
	EaseFactor  float64 `json:"ease_factor"`
	Quality     int     `json:"quality"`
	Repetitions int     `json:"repetitions"`
}

// CalibrationRouter gestiona la persistencia del calibrador pedagógico de repaso del docente.
type CalibrationRouter struct {
	repo repositories.ReviewCalibrationRepository
}

func NewCalibrationRouter(repo repositories.ReviewCalibrationRepository) *CalibrationRouter {
	return &CalibrationRouter{repo: repo}
}

func (r *CalibrationRouter) RegisterRoutes(v1 *echo.Group, authRequired, instructorOrAdmin echo.MiddlewareFunc) {
	group := v1.Group("/teacher", authRequired, instructorOrAdmin)
	group.GET("/review-calibration", r.GetCalibration)
	group.PUT("/review-calibration", r.SaveCalibration)
}

// @Tags Docencia
// @Summary Consultar teacher/review-calibration
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/teacher/calibration_router.go:GetCalibration`.
// @ID get_api_v1_teacher_review_calibration
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"ease_factor":{"type":"number"},"quality":{"type":"integer"},"repetitions":{"type":"integer"}},"title":"ReviewCalibrationPayload","type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher/review-calibration [get]
func (r *CalibrationRouter) GetCalibration(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	item, err := r.repo.GetByUserID(c.Request().Context(), userID)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar la calibración pedagógica.", err)
	}
	if item == nil {
		return c.JSON(http.StatusOK, ReviewCalibrationPayload{
			EaseFactor:  defaultEaseFactor,
			Quality:     defaultQuality,
			Repetitions: defaultRepetitions,
		})
	}

	return c.JSON(http.StatusOK, ReviewCalibrationPayload{
		EaseFactor:  item.EaseFactor,
		Quality:     item.Quality,
		Repetitions: item.Repetitions,
	})
}

// @Tags Docencia
// @Summary Guardar teacher/review-calibration
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/teacher/calibration_router.go:SaveCalibration`.
// @ID put_api_v1_teacher_review_calibration
// @Security BearerAuth
// @RequestDTO ReviewCalibrationPayload required
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"ease_factor":{"type":"number"},"quality":{"type":"integer"},"repetitions":{"type":"integer"}},"title":"ReviewCalibrationPayload","type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher/review-calibration [put]
func (r *CalibrationRouter) SaveCalibration(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	var req ReviewCalibrationPayload
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	if req.EaseFactor < 1.3 || req.EaseFactor > 3.0 {
		return response.Fail(c, http.StatusBadRequest, "El factor de facilidad debe estar entre 1.3 y 3.0.")
	}
	if req.Quality < 0 || req.Quality > 5 {
		return response.Fail(c, http.StatusBadRequest, "La calidad de respuesta debe estar entre 0 y 5.")
	}
	if req.Repetitions < 1 || req.Repetitions > 10 {
		return response.Fail(c, http.StatusBadRequest, "El número de repeticiones debe estar entre 1 y 10.")
	}

	entity := &entities.TeacherReviewCalibration{
		UserID:      userID,
		EaseFactor:  req.EaseFactor,
		Quality:     req.Quality,
		Repetitions: req.Repetitions,
	}
	if err := r.repo.Upsert(c.Request().Context(), entity); err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo guardar la calibración pedagógica.", err)
	}

	return c.JSON(http.StatusOK, req)
}
