package notification

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type AnnouncementRouter struct {
	announcementHandler *notificationdispatch.BroadcastAnnouncementHandler
	deviceRepo          domainRepo.DeviceRepository
}

func NewAnnouncementRouter(
	announcementHandler *notificationdispatch.BroadcastAnnouncementHandler,
	deviceRepo domainRepo.DeviceRepository,
) *AnnouncementRouter {
	return &AnnouncementRouter{
		announcementHandler: announcementHandler,
		deviceRepo:          deviceRepo,
	}
}

func (r *AnnouncementRouter) RegisterRoutes(v1 *echo.Group, authRequired, adminOrStaff echo.MiddlewareFunc) {
	announcementsGroup := v1.Group("/admin/announcements")
	announcementsGroup.Use(authRequired, adminOrStaff)
	announcementsGroup.POST("", r.Broadcast)

	statsGroup := v1.Group("/admin/notifications")
	statsGroup.Use(authRequired, adminOrStaff)
	statsGroup.GET("/stats", r.GetStats)
}

// @Schema PostAdminAnnouncementsRequest {"type":"object","properties":{"title":{"type":"string"},"body":{"type":"string"},"action_url":{"type":"string","nullable":true},"type":{},"target_role":{"type":"string","nullable":true},"target_cefr_level":{"type":"string","nullable":true}}}
// @Tags Notificaciones
// @Summary Enviar admin/announcements
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/notification/announcement_router.go:Broadcast`.
// @ID post_api_v1_admin_announcements
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostAdminAnnouncementsRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"nullable":true,"properties":{"devices_count":{"type":"integer"},"recipients_count":{"type":"integer"}},"title":"BroadcastAnnouncementResult","type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/admin/announcements [post]
func (r *AnnouncementRouter) Broadcast(c *echo.Context) error {
	var cmd notificationdispatch.BroadcastAnnouncementCommand
	if err := c.Bind(&cmd); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Datos de entrada inválidos.")
	}

	if adminID, ok := c.Get("user_id").(string); ok && adminID != "" {
		cmd.AdminID = adminID
	}

	res, err := r.announcementHandler.Handle(c.Request().Context(), cmd)
	if err != nil {
		return response.Fail(c, http.StatusBadRequest, err.Error())
	}

	return c.JSON(http.StatusOK, res)
}

// @Tags Notificaciones
// @Summary Consultar admin/notifications/stats
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/notification/announcement_router.go:GetStats`.
// @ID get_api_v1_admin_notifications_stats
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"active_devices_count":{"type":"integer"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/notifications/stats [get]
func (r *AnnouncementRouter) GetStats(c *echo.Context) error {
	count, err := r.deviceRepo.CountActiveTokens(c.Request().Context())
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "Error al consultar estadísticas de dispositivos.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"active_devices_count": count,
	})
}
