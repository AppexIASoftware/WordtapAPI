package notification

import (
	"net/http"
	"strconv"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/inbox"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

type InboxRouter struct{ repo inbox.Repository }

func NewInboxRouter(repo inbox.Repository) *InboxRouter { return &InboxRouter{repo: repo} }
func (r *InboxRouter) RegisterRoutes(v1 *echo.Group, auth echo.MiddlewareFunc) {
	v1.GET("/notifications", r.List, auth)
	v1.GET("/notifications/unread-count", r.UnreadCount, auth)
	v1.PUT("/notifications/read-all", r.MarkAllRead, auth)
	v1.PUT("/notifications/:id/read", r.MarkRead, auth)
}

// @Schema NotificationsResponse {"properties":{"data":{"properties":{"items":{"items":{"properties":{"action_url":{},"body":{},"classroom_notification":{},"classroom_notification_id":{},"created_at":{},"id":{},"is_read":{},"notification_type":{},"read_at":{},"sent_at":{},"title":{},"user":{},"user_id":{}},"title":"Notification","type":"object"},"nullable":true,"type":"array"},"next_cursor":{"type":"string"}},"title":"Page","type":"object"},"success":{"type":"boolean"}},"type":"object"}
// @Tags Notificaciones
// @Summary Listar notifications
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/notification/inbox.go:List`.
// @ID get_api_v1_notifications
// @Security BearerAuth
// @Params [{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"cursor","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/NotificationsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/notifications [get]
func (r *InboxRouter) List(c *echo.Context) error {
	user, ok := c.Get("user_id").(string)
	if !ok || user == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	limit := 20
	if text := c.QueryParam("limit"); text != "" {
		value, err := strconv.Atoi(text)
		if err != nil || value < 1 || value > 100 {
			return response.Fail(c, http.StatusBadRequest, "Los datos enviados no son válidos.")
		}
		limit = value
	}
	cursor, err := inbox.DecodeCursor(c.QueryParam("cursor"))
	if err != nil {
		return response.Fail(c, http.StatusBadRequest, "Los datos enviados no son válidos.")
	}
	page, err := r.repo.List(c.Request().Context(), user, limit, cursor)
	if err != nil {
		return response.Fail(c, http.StatusInternalServerError, "No se pudieron cargar las notificaciones.")
	}
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": page})
}

// @Tags Notificaciones
// @Summary Operar sobre notifications/unread-count
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/notification/inbox.go:UnreadCount`.
// @ID get_api_v1_notifications_unread_count
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"properties":{"unread_count":{"type":"integer"}},"type":"object"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/notifications/unread-count [get]
func (r *InboxRouter) UnreadCount(c *echo.Context) error {
	user, ok := c.Get("user_id").(string)
	if !ok || user == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	count, err := r.repo.UnreadCount(c.Request().Context(), user)
	if err != nil {
		return response.Fail(c, http.StatusInternalServerError, "No se pudieron cargar las notificaciones.")
	}
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": map[string]any{"unread_count": count}})
}

// @Tags Notificaciones
// @Summary Marcar notifications/{id}/read
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/notification/inbox.go:MarkRead`.
// @ID put_api_v1_notifications_id_read
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/notifications/{id}/read [put]
func (r *InboxRouter) MarkRead(c *echo.Context) error {
	user, ok := c.Get("user_id").(string)
	if !ok || user == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	id := c.Param("id")
	if _, err := uuid.Parse(id); err != nil || len(id) != 36 {
		return response.Fail(c, http.StatusBadRequest, "Los datos enviados no son válidos.")
	}
	found, err := r.repo.MarkRead(c.Request().Context(), user, id)
	if err != nil {
		return response.Fail(c, http.StatusInternalServerError, "No se pudo actualizar la notificación.")
	}
	if !found {
		return response.Fail(c, http.StatusNotFound, "No se encontró la notificación.")
	}
	return c.JSON(http.StatusOK, map[string]any{"success": true})
}

// @Tags Notificaciones
// @Summary Marcar notifications/read-all
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/notification/inbox.go:MarkAllRead`.
// @ID put_api_v1_notifications_read_all
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"properties":{"updated":{"type":"integer"}},"type":"object"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/notifications/read-all [put]
func (r *InboxRouter) MarkAllRead(c *echo.Context) error {
	user, ok := c.Get("user_id").(string)
	if !ok || user == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	bulk, ok := r.repo.(inbox.ReadAllRepository)
	if !ok {
		return response.Fail(c, http.StatusInternalServerError, "No se pudieron actualizar las notificaciones.")
	}
	updated, err := bulk.MarkAllRead(c.Request().Context(), user)
	if err != nil {
		return response.Fail(c, http.StatusInternalServerError, "No se pudieron actualizar las notificaciones.")
	}
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": map[string]any{"updated": updated}})
}
