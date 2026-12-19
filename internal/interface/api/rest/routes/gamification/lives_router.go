package gamification

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type LivesRouter struct {
	statsRepo repositories.UserLearningStatsRepository
}

func NewLivesRouter(statsRepo repositories.UserLearningStatsRepository) *LivesRouter {
	return &LivesRouter{
		statsRepo: statsRepo,
	}
}

func (r *LivesRouter) RegisterRoutes(v1 *echo.Group, authRequired echo.MiddlewareFunc) {
	group := v1.Group("/gamification/lives")
	group.Use(authRequired)

	group.GET("", r.GetLives)
	group.POST("/deduct", r.DeductLife)
}

// GetLives maneja GET /api/v1/gamification/lives
// @Schema GamificationLivesResponse {"properties":{"can_play":{"type":"boolean"},"deducts_lives":{"type":"boolean"},"lives_remaining":{"type":"integer"},"max_lives":{"type":"integer"},"next_reset_at":{"type":"string"},"total_points":{"type":"integer"},"total_stars":{"type":"integer"}},"type":"object"}
// @Tags Minijuegos y progreso
// @Summary Consultar el saldo de vidas
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/gamification/lives_router.go:GetLives`.
// @ID get_api_v1_gamification_lives
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/GamificationLivesResponse"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/gamification/lives [get]
func (r *LivesRouter) GetLives(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	params := livesParamsFromQuery(c, userID)
	if params.Context != repositories.LivesContextGlobal &&
		params.Context != repositories.LivesContextCourse &&
		params.Context != repositories.LivesContextClassroom {
		return response.Fail(c, http.StatusBadRequest, "Contexto de juego inválido.")
	}

	state, err := r.statsRepo.GetLivesState(c.Request().Context(), params)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron obtener las vidas del usuario.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"lives_remaining": state.Stats.LivesRemaining,
			"max_lives":       state.Stats.MaxLives,
			"total_stars":     state.Stats.TotalStars,
			"total_points":    state.Stats.TotalPoints,
			"can_play":        state.CanPlay,
			"deducts_lives":   state.DeductsLives,
			"next_reset_at":   formatNextResetAt(state.NextResetAt),
		},
	})
}

func livesParamsFromQuery(c *echo.Context, userID string) repositories.DeductLifeParams {
	q := c.Request().URL.Query()
	contextValue := strings.ToLower(strings.TrimSpace(q.Get("context")))
	if contextValue == "" {
		contextValue = repositories.LivesContextGlobal
	}
	return repositories.DeductLifeParams{
		UserID:        userID,
		Context:       contextValue,
		LessonID:      strings.TrimSpace(q.Get("lesson_id")),
		CourseID:      strings.TrimSpace(q.Get("course_id")),
		ClassroomID:   strings.TrimSpace(q.Get("classroom_id")),
		TeacherGameID: strings.TrimSpace(q.Get("teacher_game_id")),
	}
}

func formatNextResetAt(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

type deductLifeRequest struct {
	Context       string `json:"context"`
	LessonID      string `json:"lesson_id"`
	CourseID      string `json:"course_id"`
	ClassroomID   string `json:"classroom_id"`
	TeacherGameID string `json:"teacher_game_id"`
}

// DeductLife maneja POST /api/v1/gamification/lives/deduct
// @Tags Minijuegos y progreso
// @Summary Descontar una vida
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/gamification/lives_router.go:DeductLife`.
// @ID post_api_v1_gamification_lives_deduct
// @Security BearerAuth
// @RequestDTO deductLifeRequest optional
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"additionalProperties":{},"nullable":true,"type":"object"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/gamification/lives/deduct [post]
func (r *LivesRouter) DeductLife(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	var payload deductLifeRequest
	if c.Request().Body != nil {
		body, readErr := io.ReadAll(io.LimitReader(c.Request().Body, 4096))
		if readErr != nil {
			return response.Fail(c, http.StatusBadRequest, "Datos inválidos.")
		}
		if len(strings.TrimSpace(string(body))) > 0 {
			if err := json.Unmarshal(body, &payload); err != nil {
				return response.Fail(c, http.StatusBadRequest, "Datos inválidos.")
			}
		}
	}
	contextValue := strings.ToLower(strings.TrimSpace(payload.Context))
	if contextValue == "" {
		contextValue = repositories.LivesContextGlobal
	}
	if contextValue != repositories.LivesContextGlobal &&
		contextValue != repositories.LivesContextCourse &&
		contextValue != repositories.LivesContextClassroom {
		return response.Fail(c, http.StatusBadRequest, "Contexto de juego inválido.")
	}

	deductParams := repositories.DeductLifeParams{
		UserID:        userID,
		Context:       contextValue,
		LessonID:      strings.TrimSpace(payload.LessonID),
		CourseID:      strings.TrimSpace(payload.CourseID),
		ClassroomID:   strings.TrimSpace(payload.ClassroomID),
		TeacherGameID: strings.TrimSpace(payload.TeacherGameID),
	}
	stats, err := r.statsRepo.DeductUserLife(c.Request().Context(), deductParams)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo actualizar la vida.", err)
	}

	data := map[string]any{
		"lives_remaining": stats.LivesRemaining,
		"max_lives":       stats.MaxLives,
	}
	if state, stateErr := r.statsRepo.GetLivesState(c.Request().Context(), deductParams); stateErr == nil {
		data["can_play"] = state.CanPlay
		data["deducts_lives"] = state.DeductsLives
		data["next_reset_at"] = formatNextResetAt(state.NextResetAt)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    data,
	})
}
