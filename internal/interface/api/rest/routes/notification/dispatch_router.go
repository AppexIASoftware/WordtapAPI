package notification

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type DispatchRouter struct {
	dispatchHandler *notificationdispatch.DispatchDailyWordHandler
}

func NewDispatchRouter(dispatchHandler *notificationdispatch.DispatchDailyWordHandler) *DispatchRouter {
	return &DispatchRouter{
		dispatchHandler: dispatchHandler,
	}
}

func (r *DispatchRouter) RegisterRoutes(v1 *echo.Group, authRequired echo.MiddlewareFunc) {
	group := v1.Group("/notifications")
	group.Use(authRequired)
	group.POST("/test-dispatch", r.TestDispatch)
}

// @Tags Notificaciones
// @Summary Probar notifications/test-dispatch
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/notification/dispatch_router.go:TestDispatch`.
// @ID post_api_v1_notifications_test_dispatch
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"nullable":true,"properties":{"devices_count":{"type":"integer"},"dispatched":{"type":"boolean"},"translation":{"type":"string"},"word":{"type":"string"}},"title":"DispatchDailyWordResult","type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/notifications/test-dispatch [post]
func (r *DispatchRouter) TestDispatch(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Autenticación requerida.")
	}

	result, err := r.dispatchHandler.Handle(c.Request().Context(), notificationdispatch.DispatchDailyWordCommand{
		UserID: userID,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo despachar el recordatorio de prueba.", err)
	}

	return c.JSON(http.StatusOK, result)
}
