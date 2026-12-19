package notification

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	app "github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationprefs"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
	"github.com/labstack/echo/v5"
)

type Router struct{ repo app.Repository }

func NewRouter(repo app.Repository) *Router { return &Router{repo: repo} }

func (r *Router) RegisterRoutes(v1 *echo.Group, auth echo.MiddlewareFunc) {
	v1.GET("/notification-preferences", r.Get, auth)
	v1.PUT("/notification-preferences", r.Put, auth)
}

// @Schema Preferences {"nullable":true,"properties":{"daily_word_enabled":{"type":"boolean"},"enabled":{"type":"boolean"},"mode":{"type":"string"},"random_count":{"type":"integer"},"random_end":{"type":"string"},"random_start":{"type":"string"},"reminder_enabled":{"type":"boolean"},"schedules":{"items":{"properties":{"days":{},"enabled":{},"time":{}},"title":"Schedule","type":"object"},"nullable":true,"type":"array"},"timezone":{"type":"string"}},"title":"Preferences","type":"object"}
// @Tags Notificaciones
// @Summary Consultar notification-preferences
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/notification/preferences.go:Get`.
// @ID get_api_v1_notification_preferences
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/Preferences"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/notification-preferences [get]
func (r *Router) Get(c *echo.Context) error {
	id, ok := c.Get("user_id").(string)
	if !ok || id == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	result, err := r.repo.Get(c.Request().Context(), id)
	if err != nil {
		return response.Fail(c, http.StatusInternalServerError, "No se pudieron cargar las preferencias.")
	}
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": result})
}

// @Schema PutNotificationPreferencesRequest {"type":"object","properties":{"enabled":{"type":"boolean","nullable":true},"daily_word_enabled":{"type":"boolean","nullable":true},"reminder_enabled":{"type":"boolean","nullable":true},"timezone":{"type":"string"},"mode":{"type":"string"},"schedules":{"type":"array","items":{"type":"object","properties":{"time":{"type":"string"},"days":{"type":"array","items":{"type":"integer"}},"enabled":{"type":"boolean","nullable":true}}}},"random_count":{"type":"integer","nullable":true},"random_start":{"type":"string","nullable":true},"random_end":{"type":"string","nullable":true}}}
// @Tags Notificaciones
// @Summary Actualizar notification-preferences
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/notification/preferences.go:Put`.
// @ID put_api_v1_notification_preferences
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PutNotificationPreferencesRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/Preferences"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/notification-preferences [put]
func (r *Router) Put(c *echo.Context) error {
	id, ok := c.Get("user_id").(string)
	if !ok || id == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	var input app.Update
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, 16385))
	if err != nil || len(body) > 16384 {
		return response.Fail(c, http.StatusBadRequest, "Los datos enviados no son válidos.")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Los datos enviados no son válidos.")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return response.Fail(c, http.StatusBadRequest, "Los datos enviados no son válidos.")
	}
	if err := input.Validate(); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Los datos enviados no son válidos.")
	}
	result, err := r.repo.Put(c.Request().Context(), id, input)
	if errors.Is(err, app.ErrInvalid) {
		return response.Fail(c, http.StatusBadRequest, "Los datos enviados no son válidos.")
	}
	if err != nil {
		return response.Fail(c, http.StatusInternalServerError, "No se pudieron guardar las preferencias.")
	}
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": result})
}
