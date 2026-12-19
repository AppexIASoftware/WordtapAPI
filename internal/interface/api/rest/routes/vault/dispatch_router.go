package vault

import (
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	vaultCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/vault/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type DispatchRouter struct {
	handler *vaultCmd.DispatchVaultWordHandler
}

func NewDispatchRouter(handler *vaultCmd.DispatchVaultWordHandler) *DispatchRouter {
	return &DispatchRouter{handler: handler}
}

func (r *DispatchRouter) RegisterRoutes(v1 *echo.Group, authRequired, dispatchAccess echo.MiddlewareFunc) {
	group := v1.Group("/vault/items")
	group.Use(authRequired, dispatchAccess)
	group.POST("/:id/dispatch", r.Dispatch)
}

// @Tags Content Vault
// @Summary Enviar vault/items/{id}/dispatch
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/vault/dispatch_router.go:Dispatch`.
// @ID post_api_v1_vault_items_id_dispatch
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Request {"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"target_audience":{"type":"string"},"target_classroom_id":{"type":"string","nullable":true},"target_cefr_level":{"type":"string","nullable":true}}}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"nullable":true,"properties":{"devices_count":{"type":"integer"},"recipients_count":{"type":"integer"},"translation":{"type":"string"},"word":{"type":"string"}},"title":"DispatchVaultWordResult","type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/vault/items/{id}/dispatch [post]
func (r *DispatchRouter) Dispatch(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Autenticación requerida.")
	}

	roleStr, _ := c.Get("user_role").(string)
	userRole := entities.UserRole(strings.ToLower(strings.TrimSpace(roleStr)))

	itemID := c.Param("id")
	var body struct {
		TargetAudience    string  `json:"target_audience"`
		TargetClassroomID *string `json:"target_classroom_id"`
		TargetCEFRLevel   *string `json:"target_cefr_level"`
	}
	if err := c.Bind(&body); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Datos de entrada inválidos.")
	}

	cmd := vaultCmd.DispatchVaultWordCommand{
		ItemVaultID:       itemID,
		TargetAudience:    body.TargetAudience,
		TargetClassroomID: body.TargetClassroomID,
		TargetCEFRLevel:   body.TargetCEFRLevel,
		SenderUserID:      userID,
		SenderRole:        userRole,
	}

	res, err := r.handler.Handle(c.Request().Context(), cmd)
	if err != nil {
		if errors.Is(err, vaultCmd.ErrVaultItemNotFound) {
			return response.Fail(c, http.StatusNotFound, err.Error())
		}
		if errors.Is(err, vaultCmd.ErrClassroomForbidden) || errors.Is(err, vaultCmd.ErrGlobalDispatchForbidden) {
			return response.Fail(c, http.StatusForbidden, err.Error())
		}
		return response.Fail(c, http.StatusBadRequest, err.Error())
	}

	return c.JSON(http.StatusOK, res)
}
