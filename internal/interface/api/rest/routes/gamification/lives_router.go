package gamification

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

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
	group.POST("/refill", r.RefillLives)
}

// GetLives maneja GET /api/v1/gamification/lives
func (r *LivesRouter) GetLives(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	stats, err := r.statsRepo.GetLearningStats(c.Request().Context(), userID)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron obtener las vidas del usuario.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"lives_remaining": stats.LivesRemaining,
			"max_lives":       stats.MaxLives,
			"total_stars":     stats.TotalStars,
			"total_points":    stats.TotalPoints,
		},
	})
}

type deductLifeRequest struct {
	Context  string `json:"context"`
	LessonID string `json:"lesson_id"`
	CourseID string `json:"course_id"`
}

// DeductLife maneja POST /api/v1/gamification/lives/deduct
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

	stats, err := r.statsRepo.DeductUserLife(c.Request().Context(), repositories.DeductLifeParams{
		UserID:   userID,
		Context:  contextValue,
		LessonID: strings.TrimSpace(payload.LessonID),
		CourseID: strings.TrimSpace(payload.CourseID),
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo actualizar la vida.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"lives_remaining": stats.LivesRemaining,
			"max_lives":       stats.MaxLives,
		},
	})
}

// RefillLives maneja POST /api/v1/gamification/lives/refill
func (r *LivesRouter) RefillLives(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	stats, err := r.statsRepo.RefillUserLives(c.Request().Context(), userID)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron recargar las vidas.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"lives_remaining": stats.LivesRemaining,
			"max_lives":       stats.MaxLives,
		},
	})
}
