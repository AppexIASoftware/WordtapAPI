package gamification

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/gamification/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/gamification/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type ProgressRouter struct {
	finishHandler  *commands.RecordGameVictoryHandler
	summaryHandler *queries.GetUserProgressHandler
}

func NewProgressRouter(
	finishHandler *commands.RecordGameVictoryHandler,
	summaryHandler *queries.GetUserProgressHandler,
) *ProgressRouter {
	return &ProgressRouter{
		finishHandler:  finishHandler,
		summaryHandler: summaryHandler,
	}
}

func (r *ProgressRouter) RegisterRoutes(v1 *echo.Group, authRequired echo.MiddlewareFunc) {
	group := v1.Group("/gamification/progress")
	group.Use(authRequired)

	group.POST("/finish", r.FinishGameProgress)
	group.GET("/summary", r.GetProgressSummary)
}

type FinishGameProgressRequest struct {
	LessonID       string `json:"lesson_id"`
	TeacherGameID  string `json:"teacher_game_id"`
	ClassroomID    string `json:"classroom_id"`
	StarsEarned    int    `json:"stars_earned"`
	WordsPracticed int    `json:"words_practiced"`
}

// FinishGameProgress maneja POST /api/v1/gamification/progress/finish
// @Schema RecordProgressResult {"nullable":true,"properties":{"current_streak_days":{"type":"integer"},"games_completed":{"type":"integer"},"lesson_completed":{"type":"boolean"},"lessons_completed":{"type":"integer"},"points_earned":{"type":"integer"},"stars_earned":{"type":"integer"},"total_points":{"type":"integer"},"total_stars":{"type":"integer"},"words_learned":{"type":"integer"}},"title":"RecordProgressResult","type":"object"}
// @Tags Minijuegos y progreso
// @Summary Registrar gamification/progress/finish
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/gamification/progress_router.go:FinishGameProgress`.
// @ID post_api_v1_gamification_progress_finish
// @Security BearerAuth
// @RequestDTO FinishGameProgressRequest required
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/RecordProgressResult"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"409":{"description":"Conflicto con el estado actual.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/gamification/progress/finish [post]
func (r *ProgressRouter) FinishGameProgress(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	var req FinishGameProgressRequest
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Datos de progreso inválidos.")
	}

	result, err := r.finishHandler.Handle(c.Request().Context(), commands.RecordGameVictoryCommand{
		UserID:         userID,
		LessonID:       req.LessonID,
		TeacherGameID:  req.TeacherGameID,
		ClassroomID:    req.ClassroomID,
		StarsEarned:    req.StarsEarned,
		WordsPracticed: req.WordsPracticed,
	})
	if err != nil {
		if errors.Is(err, repositories.ErrGameOutOfSequence) {
			return response.Fail(c, http.StatusConflict, "Primero completá el juego anterior de esta lección.")
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo registrar el progreso del juego.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    result,
	})
}

// GetProgressSummary maneja GET /api/v1/gamification/progress/summary
// @Schema UserProgressSummaryDTO {"nullable":true,"properties":{"accuracy_percent":{"type":"number"},"completed_game_ids":{"items":{"type":"string"},"nullable":true,"type":"array"},"completed_lesson_ids":{"items":{"type":"string"},"nullable":true,"type":"array"},"current_streak_days":{"type":"integer"},"games_completed":{"type":"integer"},"lessons_completed":{"type":"integer"},"lives_remaining":{"type":"integer"},"longest_streak_days":{"type":"integer"},"max_lives":{"type":"integer"},"total_points":{"type":"integer"},"total_stars":{"type":"integer"},"words_learned":{"type":"integer"}},"title":"UserProgressSummaryDTO","type":"object"}
// @Tags Minijuegos y progreso
// @Summary Consultar gamification/progress/summary
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/gamification/progress_router.go:GetProgressSummary`.
// @ID get_api_v1_gamification_progress_summary
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/UserProgressSummaryDTO"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/gamification/progress/summary [get]
func (r *ProgressRouter) GetProgressSummary(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	summary, err := r.summaryHandler.Handle(c.Request().Context(), queries.GetUserProgressQuery{
		UserID: userID,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo obtener el resumen de progreso.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    summary,
	})
}
