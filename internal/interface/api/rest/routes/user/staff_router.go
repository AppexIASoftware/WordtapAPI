package user

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"

	userCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/user/commands"
	userQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/user/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/auditlog"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type StaffRouter struct {
	listHandler      *userQuery.ListStaffHandler
	provisionHandler *userCmd.ProvisionStaffHandler
	statusHandler    *userCmd.UpdateStaffStatusHandler
	deleteHandler    *userCmd.DeleteStaffHandler
	auditRepo        domainRepo.AuditRepository
}

func NewStaffRouter(
	listHandler *userQuery.ListStaffHandler,
	provisionHandler *userCmd.ProvisionStaffHandler,
	statusHandler *userCmd.UpdateStaffStatusHandler,
	deleteHandler *userCmd.DeleteStaffHandler,
) *StaffRouter {
	return &StaffRouter{
		listHandler:      listHandler,
		provisionHandler: provisionHandler,
		statusHandler:    statusHandler,
		deleteHandler:    deleteHandler,
	}
}

// WithAuditRepo attaches an optional AuditRepository for staff mutations.
func (r *StaffRouter) WithAuditRepo(repo domainRepo.AuditRepository) *StaffRouter {
	r.auditRepo = repo
	return r
}

func (r *StaffRouter) RegisterRoutes(
	v1 *echo.Group,
	authRequired echo.MiddlewareFunc,
	adminOrModerator echo.MiddlewareFunc,
	adminOnly echo.MiddlewareFunc,
) {
	staffGroup := v1.Group("/admin/staff")
	staffGroup.Use(authRequired)
	staffGroup.GET("", r.ListStaff, adminOrModerator)
	staffGroup.POST("", r.ProvisionStaff, adminOnly)
	staffGroup.PATCH("/:id/status", r.UpdateStatus, adminOnly)
	staffGroup.DELETE("/:id", r.DeleteStaff, adminOnly)
}

type ProvisionStaffRequest struct {
	Email string            `json:"email"`
	Name  string            `json:"name"`
	Role  entities.UserRole `json:"role"`
}

type UpdateStaffStatusRequest struct {
	IsActive bool `json:"is_active"`
}

// @Schema StaffUserDTOForGetAdminStaffResponse {"properties":{"access_tier":{"type":"string"},"avatar_url":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"email":{"type":"string"},"id":{"type":"string"},"is_active":{"type":"boolean"},"name":{"type":"string"},"role":{"type":"string"}},"title":"StaffUserDTOForGetAdminStaffResponse","type":"object"}
// @Tags Usuarios y estudiantes
// @Summary Listar admin/staff
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/user/staff_router.go:ListStaff`.
// @ID get_api_v1_admin_staff
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"staff":{"items":{"$ref":"#/components/schemas/StaffUserDTOForGetAdminStaffResponse"},"nullable":true,"type":"array"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/staff [get]
func (r *StaffRouter) ListStaff(c *echo.Context) error {
	staff, err := r.listHandler.Handle(c.Request().Context())
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo consultar el directorio de staff.", err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"staff": staff,
	})
}

// @Schema PostAdminStaffResponse {"type":"object","properties":{"id":{"type":"string"},"email":{"type":"string"},"name":{"type":"string"},"avatar_url":{"type":"string","nullable":true},"role":{"type":"string"},"access_tier":{"type":"string"},"is_active":{"type":"boolean"},"created_at":{"type":"string","format":"date-time"}}}
// @Tags Usuarios y estudiantes
// @Summary Crear admin/staff
// @Description Acceso: sesión Bearer requerida. Administrador. Implementación: `internal/interface/api/rest/routes/user/staff_router.go:ProvisionStaff`.
// @ID post_api_v1_admin_staff
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"email":{"type":"string"},"name":{"type":"string"},"role":{"type":"string"}}}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"type":"object","properties":{"user":{"$ref":"#/components/schemas/PostAdminStaffResponse"},"created":{"type":"boolean"}}}}}},"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"type":"object","properties":{"user":{"$ref":"#/components/schemas/PostAdminStaffResponse"},"created":{"type":"boolean"}}}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/staff [post]
func (r *StaffRouter) ProvisionStaff(c *echo.Context) error {
	requesterID, _ := c.Get("user_id").(string)
	var req ProvisionStaffRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	result, err := r.provisionHandler.Handle(c.Request().Context(), userCmd.ProvisionStaffCommand{
		RequesterID: requesterID,
		Email:       req.Email,
		Name:        req.Name,
		Role:        req.Role,
	})
	if err != nil {
		if errors.Is(err, userCmd.ErrInvalidStaffEmail) || errors.Is(err, userCmd.ErrInvalidStaffRole) {
			return response.Fail(c, http.StatusBadRequest, err.Error())
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo provisionar el usuario de staff.", err)
	}

	status := http.StatusOK
	if result.Created {
		status = http.StatusCreated
	}
	auditlog.Record(c, r.auditRepo, "STAFF_PROVISION", "staff", result.User.ID, map[string]any{
		"summary": "Provisionó o actualizó miembro del equipo",
		"email":   req.Email,
		"role":    req.Role,
		"created": result.Created,
	})
	return c.JSON(status, result)
}

// @Schema StaffUserDTOForPatchAdminStaffByIdStatusResponse {"nullable":true,"properties":{"access_tier":{"type":"string"},"avatar_url":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"email":{"type":"string"},"id":{"type":"string"},"is_active":{"type":"boolean"},"name":{"type":"string"},"role":{"type":"string"}},"title":"StaffUserDTOForPatchAdminStaffByIdStatusResponse","type":"object"}
// @Tags Usuarios y estudiantes
// @Summary Actualizar admin/staff/{id}/status
// @Description Acceso: sesión Bearer requerida. Administrador. Implementación: `internal/interface/api/rest/routes/user/staff_router.go:UpdateStatus`.
// @ID patch_api_v1_admin_staff_id_status
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @RequestDTO UpdateStaffStatusRequest required
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"user":{"$ref":"#/components/schemas/StaffUserDTOForPatchAdminStaffByIdStatusResponse"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/staff/{id}/status [patch]
func (r *StaffRouter) UpdateStatus(c *echo.Context) error {
	requesterID, _ := c.Get("user_id").(string)
	targetID := c.Param("id")

	var req UpdateStaffStatusRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	updated, err := r.statusHandler.Handle(c.Request().Context(), userCmd.UpdateStaffStatusCommand{
		RequesterID:  requesterID,
		TargetUserID: targetID,
		IsActive:     req.IsActive,
	})
	if err != nil {
		if errors.Is(err, userCmd.ErrCannotSuspendSelf) || errors.Is(err, userCmd.ErrTargetUserMissing) {
			return response.Fail(c, http.StatusBadRequest, err.Error())
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.Fail(c, http.StatusNotFound, "Usuario no encontrado.")
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo actualizar el estado del usuario.", err)
	}

	auditlog.Record(c, r.auditRepo, "STAFF_STATUS_UPDATE", "staff", targetID, map[string]any{
		"summary":   "Actualizó estado de acceso del miembro",
		"is_active": req.IsActive,
	})
	return c.JSON(http.StatusOK, map[string]any{
		"user": updated,
	})
}

// @Tags Usuarios y estudiantes
// @Summary Eliminar admin/staff/{id}
// @Description Acceso: sesión Bearer requerida. Administrador. Implementación: `internal/interface/api/rest/routes/user/staff_router.go:DeleteStaff`.
// @ID delete_api_v1_admin_staff_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"deleted":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"409":{"description":"Conflicto con el estado actual.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/staff/{id} [delete]
func (r *StaffRouter) DeleteStaff(c *echo.Context) error {
	requesterID, _ := c.Get("user_id").(string)
	targetID := c.Param("id")

	err := r.deleteHandler.Handle(c.Request().Context(), userCmd.DeleteStaffCommand{
		RequesterID:  requesterID,
		TargetUserID: targetID,
	})
	if err != nil {
		if errors.Is(err, userCmd.ErrCannotDeleteSelf) || errors.Is(err, userCmd.ErrTargetUserMissing) {
			return response.Fail(c, http.StatusBadRequest, err.Error())
		}
		if errors.Is(err, userCmd.ErrUserHasBillingRecords) {
			return response.Fail(c, http.StatusConflict, err.Error())
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.Fail(c, http.StatusNotFound, "Usuario no encontrado.")
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo eliminar el usuario.", err)
	}

	auditlog.Record(c, r.auditRepo, "STAFF_DELETE", "staff", targetID, map[string]any{
		"summary": "Eliminó miembro del directorio de staff",
	})
	return c.JSON(http.StatusOK, map[string]any{
		"deleted": true,
	})
}
