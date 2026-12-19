package catalog

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/catalog/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

// UnlockRouter expone el estado de desbloqueo progresivo del catálogo para el
// usuario autenticado.
type UnlockRouter struct {
	unlockStateHandler *queries.GetCatalogUnlockStateHandler
}

func NewUnlockRouter(unlockStateHandler *queries.GetCatalogUnlockStateHandler) *UnlockRouter {
	return &UnlockRouter{unlockStateHandler: unlockStateHandler}
}

func (r *UnlockRouter) RegisterRoutes(v1 *echo.Group, authRequired echo.MiddlewareFunc) {
	group := v1.Group("/catalog")
	group.Use(authRequired)

	group.GET("/unlock-state", r.GetUnlockState)
}

// GetUnlockState maneja GET /api/v1/catalog/unlock-state
// @Schema CatalogUnlockStateDTO {"nullable":true,"properties":{"courses":{"additionalProperties":{"properties":{"reason":{},"requires":{}},"title":"LockStateDTO","type":"object"},"nullable":true,"type":"object"},"current_level":{"type":"string"},"games":{"additionalProperties":{"properties":{"reason":{},"requires":{}},"title":"LockStateDTO","type":"object"},"nullable":true,"type":"object"},"lessons":{"additionalProperties":{"properties":{"reason":{},"requires":{}},"title":"LockStateDTO","type":"object"},"nullable":true,"type":"object"}},"title":"CatalogUnlockStateDTO","type":"object"}
// @Tags Catálogo
// @Summary Consultar catalog/unlock-state
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/catalog/unlock_router.go:GetUnlockState`.
// @ID get_api_v1_catalog_unlock_state
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/CatalogUnlockStateDTO"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/catalog/unlock-state [get]
func (r *UnlockRouter) GetUnlockState(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	state, err := r.unlockStateHandler.Handle(c.Request().Context(), queries.GetCatalogUnlockStateQuery{
		UserID: userID,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo obtener el estado del catálogo.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    state,
	})
}
