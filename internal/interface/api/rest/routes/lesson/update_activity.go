package lesson

import (
	"net/http"

	lessoncommands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/lesson/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
	"github.com/labstack/echo/v5"
)

type UpdateLessonGameActivityRequest struct {
	BaseArchetype    string  `json:"base_archetype"`
	Title            string  `json:"title"`
	Description      *string `json:"description"`
	TimeLimitSeconds int     `json:"time_limit_seconds"`
	AllowedMistakes  int     `json:"allowed_mistakes"`
	RewardXP         int     `json:"reward_xp"`
	ItemCount        int     `json:"item_count"`
}

// @Schema PutLessonsByIdGamesByGameIdRequest {"type":"object","properties":{"base_archetype":{"type":"string"},"title":{"type":"string"},"description":{"type":"string","nullable":true},"time_limit_seconds":{"type":"integer"},"allowed_mistakes":{"type":"integer"},"reward_xp":{"type":"integer"},"item_count":{"type":"integer"}}}
// @Tags Lecciones
// @Summary Actualizar lessons/{id}/games/{game_id}
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/lesson/update_activity.go:UpdateActivity`.
// @ID put_api_v1_lessons_id_games_game_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}},{"name":"game_id","in":"path","required":true,"schema":{"type":"string"}}]
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PutLessonsByIdGamesByGameIdRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/TeacherGameForPostLessonsByIdGamesCreateResponse"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"409":{"description":"Conflicto con el estado actual.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"422":{"description":"Datos no procesables."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/lessons/{id}/games/{game_id} [put]
func (r *LessonGameRouter) UpdateActivity(c *echo.Context) error {
	var req UpdateLessonGameActivityRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	userID, _ := c.Get("user_id").(string)
	role, _ := c.Get("user_role").(string)

	updated, err := r.updateActivityHandler.Handle(c.Request().Context(), lessoncommands.UpdateLessonGameActivityCommand{
		LessonID:         c.Param("id"),
		GameID:           c.Param("game_id"),
		RequesterID:      userID,
		RequesterRole:    entities.UserRole(role),
		BaseArchetype:    req.BaseArchetype,
		Title:            req.Title,
		Description:      req.Description,
		TimeLimitSeconds: req.TimeLimitSeconds,
		AllowedMistakes:  req.AllowedMistakes,
		RewardXP:         req.RewardXP,
		ItemCount:        req.ItemCount,
	})
	if err != nil {
		return writeLessonGameError(c, err, "No se pudo actualizar la actividad.")
	}

	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": updated})
}
