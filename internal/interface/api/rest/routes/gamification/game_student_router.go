package gamification

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/gamification/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type GameStudentRouter struct {
	listStudentGamesHandler *queries.ListStudentTeacherGamesHandler
	getStudentGameHandler   *queries.GetStudentTeacherGameDetailHandler
}

func NewGameStudentRouter(
	listStudentGamesHandler *queries.ListStudentTeacherGamesHandler,
	getStudentGameHandler *queries.GetStudentTeacherGameDetailHandler,
) *GameStudentRouter {
	return &GameStudentRouter{
		listStudentGamesHandler: listStudentGamesHandler,
		getStudentGameHandler:   getStudentGameHandler,
	}
}

func (r *GameStudentRouter) RegisterRoutes(
	v1 *echo.Group,
	authRequired echo.MiddlewareFunc,
) {
	studentGamesGroup := v1.Group("/games/student")
	studentGamesGroup.Use(authRequired)
	studentGamesGroup.GET("", r.ListStudentGames)
	studentGamesGroup.GET("/:id", r.GetStudentGameDetail)
}

// @Tags Minijuegos y progreso
// @Summary Listar games/student
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/gamification/game_student_router.go:ListStudentGames`.
// @ID get_api_v1_games_student
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"items":{"additionalProperties":{},"nullable":true,"type":"object"},"nullable":true,"type":"array"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/games/student [get]
func (r *GameStudentRouter) ListStudentGames(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	games, err := r.listStudentGamesHandler.Handle(c.Request().Context(), queries.ListStudentTeacherGamesQuery{
		StudentID: userID,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar las actividades de tus docentes.", err)
	}

	payload := make([]map[string]any, 0, len(games))
	for _, g := range games {
		payload = append(payload, formatTeacherGameDTO(&g))
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    payload,
	})
}

// @Tags Minijuegos y progreso
// @Summary Consultar games/student/{id}
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/gamification/game_student_router.go:GetStudentGameDetail`.
// @ID get_api_v1_games_student_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"additionalProperties":{},"nullable":true,"type":"object"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/games/student/{id} [get]
func (r *GameStudentRouter) GetStudentGameDetail(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	id := c.Param("id")
	if id == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la actividad.")
	}

	game, err := r.getStudentGameHandler.Handle(c.Request().Context(), queries.GetStudentTeacherGameDetailQuery{
		StudentID: userID,
		GameID:    id,
	})
	if err != nil {
		return response.Error(c, http.StatusNotFound, "No se encontró la actividad o no tienes acceso.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    formatTeacherGameDTO(game),
	})
}
