package setting

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	settingCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/platform_setting/commands"
	settingQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/platform_setting/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/auditlog"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type SettingRouter struct {
	getPublicHandler *settingQuery.GetPublicSettingsHandler
	getAllHandler    *settingQuery.GetAllSettingsHandler
	setHandler       *settingCmd.SetPlatformSettingHandler
	auditRepo        domainRepo.AuditRepository
	rbacEvaluator    *access.RBACPolicyEvaluator
}

func NewSettingRouter(
	getPublicHandler *settingQuery.GetPublicSettingsHandler,
	getAllHandler *settingQuery.GetAllSettingsHandler,
	setHandler *settingCmd.SetPlatformSettingHandler,
) *SettingRouter {
	return &SettingRouter{
		getPublicHandler: getPublicHandler,
		getAllHandler:    getAllHandler,
		setHandler:       setHandler,
	}
}

// WithAuditRepo attaches an optional AuditRepository for platform setting updates.
func (r *SettingRouter) WithAuditRepo(repo domainRepo.AuditRepository) *SettingRouter {
	r.auditRepo = repo
	return r
}

// WithRBACEvaluator attaches the dynamic RBAC policy evaluator for /rbac/me lookups.
func (r *SettingRouter) WithRBACEvaluator(eval *access.RBACPolicyEvaluator) *SettingRouter {
	r.rbacEvaluator = eval
	return r
}

func (r *SettingRouter) RegisterRoutes(
	v1 *echo.Group,
	authMiddleware echo.MiddlewareFunc,
	adminOnly echo.MiddlewareFunc,
) {
	// Endpoint público
	v1.GET("/public-settings", r.GetPublicSettings)

	// Permisos efectivos del usuario autenticado
	v1.GET("/rbac/me", r.GetMyRBACPermissions, authMiddleware)

	// Endpoints administrativos
	adminGroup := v1.Group("/admin/settings")
	adminGroup.Use(authMiddleware, adminOnly)
	adminGroup.GET("", r.GetAllSettings)
	adminGroup.PUT("", r.UpdateSetting)
}

// GetMyRBACPermissions returns the evaluated RBAC permission map for the authenticated user's role.
// @Tags Configuración
// @Summary Consultar rbac/me
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/setting/setting_router.go:GetMyRBACPermissions`.
// @ID get_api_v1_rbac_me
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"permissions":{"additionalProperties":{"type":"boolean"},"nullable":true,"type":"object"},"role":{"type":"string"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/rbac/me [get]
func (r *SettingRouter) GetMyRBACPermissions(c *echo.Context) error {
	roleStr, _ := c.Get("user_role").(string)
	role := entities.UserRole(strings.ToLower(strings.TrimSpace(roleStr)))
	var perms map[string]bool
	if r.rbacEvaluator != nil {
		perms = r.rbacEvaluator.PermissionsForRole(c.Request().Context(), role)
	} else {
		perms = map[string]bool{}
	}
	return c.JSON(http.StatusOK, map[string]any{
		"role":        string(role),
		"permissions": perms,
	})
}

// @Tags Configuración
// @Summary Consultar public-settings
// @Description Acceso: sin sesión Bearer. Implementación: `internal/interface/api/rest/routes/setting/setting_router.go:GetPublicSettings`.
// @ID get_api_v1_public_settings
// @Security Public
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"nullable":true,"properties":{"company_name":{"type":"string"},"contact_email":{"type":"string"},"support_url":{"type":"string"}},"title":"PublicSettingsDTO","type":"object"}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/public-settings [get]
func (r *SettingRouter) GetPublicSettings(c *echo.Context) error {
	ctx := c.Request().Context()
	settings, err := r.getPublicHandler.Handle(ctx)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar la configuración pública.", err)
	}
	return c.JSON(http.StatusOK, settings)
}

// @Tags Configuración
// @Summary Consultar admin/settings
// @Description Acceso: sesión Bearer requerida. Administrador. Implementación: `internal/interface/api/rest/routes/setting/setting_router.go:GetAllSettings`.
// @ID get_api_v1_admin_settings
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"items":{"properties":{"description":{"nullable":true,"type":"string"},"key":{"type":"string"},"updated_at":{"format":"date-time","type":"string"},"value":{"type":"string"}},"title":"PlatformSetting","type":"object"},"nullable":true,"type":"array"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/settings [get]
func (r *SettingRouter) GetAllSettings(c *echo.Context) error {
	ctx := c.Request().Context()
	settings, err := r.getAllHandler.Handle(ctx)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar la configuración de la plataforma.", err)
	}
	return c.JSON(http.StatusOK, settings)
}

type UpdateSettingRequest struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// @Tags Configuración
// @Summary Actualizar admin/settings
// @Description Acceso: sesión Bearer requerida. Administrador. Implementación: `internal/interface/api/rest/routes/setting/setting_router.go:UpdateSetting`.
// @ID put_api_v1_admin_settings
// @Security BearerAuth
// @RequestDTO UpdateSettingRequest required
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"key":{"type":"string"},"status":{"type":"string"},"value":{"type":"string"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/admin/settings [put]
func (r *SettingRouter) UpdateSetting(c *echo.Context) error {
	var req UpdateSettingRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	ctx := c.Request().Context()
	if err := r.setHandler.Handle(ctx, settingCmd.SetPlatformSettingCommand{
		Key:   req.Key,
		Value: req.Value,
	}); err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo actualizar la configuración.", err)
	}

	auditlog.Record(c, r.auditRepo, "SETTING_UPDATE", "platform_setting", req.Key, map[string]any{
		"summary": "Actualizó configuración de plataforma / monetización",
		"key":     req.Key,
		"value":   req.Value,
	})
	return c.JSON(http.StatusOK, map[string]any{
		"status": "success",
		"key":    req.Key,
		"value":  req.Value,
	})
}
