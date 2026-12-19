package teacher_application

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	appCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/teacher_application/commands"
	appQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/teacher_application/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type TeacherApplicationRouter struct {
	applyHandler    *appCmd.ApplyTeacherHandler
	reviewHandler   *appCmd.ReviewApplicationHandler
	deleteHandler   *appCmd.DeleteApplicationHandler
	myStatusHandler *appQuery.GetMyApplicationHandler
	listHandler     *appQuery.ListApplicationsHandler
}

func NewTeacherApplicationRouter(
	applyHandler *appCmd.ApplyTeacherHandler,
	reviewHandler *appCmd.ReviewApplicationHandler,
	deleteHandler *appCmd.DeleteApplicationHandler,
	myStatusHandler *appQuery.GetMyApplicationHandler,
	listHandler *appQuery.ListApplicationsHandler,
) *TeacherApplicationRouter {
	return &TeacherApplicationRouter{
		applyHandler:    applyHandler,
		reviewHandler:   reviewHandler,
		deleteHandler:   deleteHandler,
		myStatusHandler: myStatusHandler,
		listHandler:     listHandler,
	}
}

func (r *TeacherApplicationRouter) RegisterRoutes(
	v1 *echo.Group,
	authMiddleware echo.MiddlewareFunc,
	adminOrModerator echo.MiddlewareFunc,
) {
	// Rutas para postulantes autenticados
	appGroup := v1.Group("/teacher-applications")
	appGroup.Use(authMiddleware)
	appGroup.POST("", r.Apply)
	appGroup.GET("/my-status", r.GetMyStatus)

	// Rutas de administración y moderación
	adminGroup := v1.Group("/admin/teacher-applications")
	adminGroup.Use(authMiddleware, adminOrModerator)
	adminGroup.GET("", r.List)
	adminGroup.POST("/:id/approve", r.Approve)
	adminGroup.POST("/:id/reject", r.Reject)
	adminGroup.POST("/:id/suspend", r.Suspend)
	adminGroup.POST("/:id/reactivate", r.Reactivate)
	adminGroup.DELETE("/:id", r.Delete)
}

type ApplyRequest struct {
	Bio       *string `json:"bio"`
	Specialty *string `json:"specialty"`
}

// @Tags Postulaciones docentes
// @Summary Postular teacher-applications
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/teacher_application/teacher_application_router.go:Apply`.
// @ID post_api_v1_teacher_applications
// @Security BearerAuth
// @RequestDTO ApplyRequest optional
// @Responses {"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/TeacherApplicationForPostTeacherApplicationsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/teacher-applications [post]
func (r *TeacherApplicationRouter) Apply(c *echo.Context) error {
	userIDVal := c.Get("user_id")
	userID, ok := userIDVal.(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	var req ApplyRequest
	_ = c.Bind(&req)

	ctx := c.Request().Context()
	app, err := r.applyHandler.Handle(ctx, appCmd.ApplyTeacherCommand{
		UserID:    userID,
		Bio:       req.Bio,
		Specialty: req.Specialty,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo enviar la postulación.", err)
	}

	return c.JSON(http.StatusCreated, app)
}

// @Schema TeacherApplicationStatusDTO {"nullable":true,"properties":{"application_id":{"nullable":true,"type":"string"},"bio":{"nullable":true,"type":"string"},"created_at":{"nullable":true,"type":"string"},"rejection_reason":{"nullable":true,"type":"string"},"specialty":{"nullable":true,"type":"string"},"status":{"type":"string"}},"title":"TeacherApplicationStatusDTO","type":"object"}
// @Tags Postulaciones docentes
// @Summary Consultar teacher-applications/my-status
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/teacher_application/teacher_application_router.go:GetMyStatus`.
// @ID get_api_v1_teacher_applications_my_status
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/TeacherApplicationStatusDTO"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher-applications/my-status [get]
func (r *TeacherApplicationRouter) GetMyStatus(c *echo.Context) error {
	userIDVal := c.Get("user_id")
	userID, ok := userIDVal.(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	ctx := c.Request().Context()
	status, err := r.myStatusHandler.Handle(ctx, appQuery.GetMyApplicationQuery{
		UserID: userID,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo consultar el estado de tu postulación.", err)
	}

	return c.JSON(http.StatusOK, status)
}

// @Schema TeacherApplicationForGetAdminTeacherApplicationsResponseApplications {"properties":{"bio":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"id":{"type":"string"},"rejection_reason":{"nullable":true,"type":"string"},"reviewed_at":{"format":"date-time","nullable":true,"type":"string"},"reviewed_by":{"nullable":true,"type":"string"},"reviewer":{"$ref":"#/components/schemas/TeacherVaultAuthor"},"specialty":{"nullable":true,"type":"string"},"status":{"type":"string"},"updated_at":{"format":"date-time","type":"string"},"user":{"$ref":"#/components/schemas/TeacherVaultAuthor"},"user_id":{"type":"string"}},"title":"TeacherApplicationForGetAdminTeacherApplicationsResponseApplications","type":"object"}
// @Tags Postulaciones docentes
// @Summary Listar admin/teacher-applications
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/teacher_application/teacher_application_router.go:List`.
// @ID get_api_v1_admin_teacher_applications
// @Security BearerAuth
// @Params [{"name":"status","in":"query","schema":{"type":"string"}},{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"offset","in":"query","schema":{"type":"integer"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"nullable":true,"properties":{"applications":{"items":{"$ref":"#/components/schemas/TeacherApplicationForGetAdminTeacherApplicationsResponseApplications"},"nullable":true,"type":"array"},"limit":{"type":"integer"},"offset":{"type":"integer"},"total":{"type":"integer"}},"title":"ListApplicationsResultDTO","type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/teacher-applications [get]
func (r *TeacherApplicationRouter) List(c *echo.Context) error {
	statusParam := strings.TrimSpace(c.QueryParam("status"))
	var statusPtr *entities.ApplicationStatus
	if statusParam != "" {
		st := entities.ApplicationStatus(statusParam)
		statusPtr = &st
	}

	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	offset, _ := strconv.Atoi(c.QueryParam("offset"))

	ctx := c.Request().Context()
	res, err := r.listHandler.Handle(ctx, appQuery.ListApplicationsQuery{
		Status: statusPtr,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar las postulaciones.", err)
	}

	return c.JSON(http.StatusOK, res)
}

// @Schema TeacherApplicationForPostTeacherApplicationsResponse {"nullable":true,"properties":{"bio":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"id":{"type":"string"},"rejection_reason":{"nullable":true,"type":"string"},"reviewed_at":{"format":"date-time","nullable":true,"type":"string"},"reviewed_by":{"nullable":true,"type":"string"},"reviewer":{"$ref":"#/components/schemas/CurrentAccountUser"},"specialty":{"nullable":true,"type":"string"},"status":{"type":"string"},"updated_at":{"format":"date-time","type":"string"},"user":{"$ref":"#/components/schemas/CurrentAccountUser"},"user_id":{"type":"string"}},"title":"TeacherApplicationForPostTeacherApplicationsResponse","type":"object"}
// @Tags Postulaciones docentes
// @Summary Aprobar admin/teacher-applications/{id}/approve
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/teacher_application/teacher_application_router.go:Approve`.
// @ID post_api_v1_admin_teacher_applications_id_approve
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/TeacherApplicationForPostTeacherApplicationsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/admin/teacher-applications/{id}/approve [post]
func (r *TeacherApplicationRouter) Approve(c *echo.Context) error {
	appID := c.Param("id")
	if appID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la postulación.")
	}

	reviewerID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)

	ctx := c.Request().Context()
	app, err := r.reviewHandler.Handle(ctx, appCmd.ReviewApplicationCommand{
		ApplicationID: appID,
		ReviewerID:    reviewerID,
		ReviewerRole:  entities.UserRole(roleStr),
		Action:        "approve",
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo aprobar la postulación.", err)
	}

	return c.JSON(http.StatusOK, app)
}

type RejectRequest struct {
	Reason string `json:"reason"`
}

// @Tags Postulaciones docentes
// @Summary Rechazar admin/teacher-applications/{id}/reject
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/teacher_application/teacher_application_router.go:Reject`.
// @ID post_api_v1_admin_teacher_applications_id_reject
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @RequestDTO RejectRequest optional
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/TeacherApplicationForPostTeacherApplicationsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/admin/teacher-applications/{id}/reject [post]
func (r *TeacherApplicationRouter) Reject(c *echo.Context) error {
	appID := c.Param("id")
	if appID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la postulación.")
	}

	var req RejectRequest
	_ = c.Bind(&req)

	reviewerID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)

	ctx := c.Request().Context()
	app, err := r.reviewHandler.Handle(ctx, appCmd.ReviewApplicationCommand{
		ApplicationID:   appID,
		ReviewerID:      reviewerID,
		ReviewerRole:    entities.UserRole(roleStr),
		Action:          "reject",
		RejectionReason: req.Reason,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo rechazar la postulación.", err)
	}

	return c.JSON(http.StatusOK, app)
}

type SuspendRequest struct {
	Reason string `json:"reason"`
}

// @Tags Postulaciones docentes
// @Summary Suspender admin/teacher-applications/{id}/suspend
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/teacher_application/teacher_application_router.go:Suspend`.
// @ID post_api_v1_admin_teacher_applications_id_suspend
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @RequestDTO SuspendRequest optional
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/TeacherApplicationForPostTeacherApplicationsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/admin/teacher-applications/{id}/suspend [post]
func (r *TeacherApplicationRouter) Suspend(c *echo.Context) error {
	appID := c.Param("id")
	if appID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la postulación.")
	}

	var req SuspendRequest
	_ = c.Bind(&req)

	reviewerID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)

	ctx := c.Request().Context()
	app, err := r.reviewHandler.Handle(ctx, appCmd.ReviewApplicationCommand{
		ApplicationID:   appID,
		ReviewerID:      reviewerID,
		ReviewerRole:    entities.UserRole(roleStr),
		Action:          "suspend",
		RejectionReason: req.Reason,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo suspender la postulación.", err)
	}

	return c.JSON(http.StatusOK, app)
}

// @Tags Postulaciones docentes
// @Summary Reactivar admin/teacher-applications/{id}/reactivate
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/teacher_application/teacher_application_router.go:Reactivate`.
// @ID post_api_v1_admin_teacher_applications_id_reactivate
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/TeacherApplicationForPostTeacherApplicationsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/admin/teacher-applications/{id}/reactivate [post]
func (r *TeacherApplicationRouter) Reactivate(c *echo.Context) error {
	appID := c.Param("id")
	if appID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la postulación.")
	}

	reviewerID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)

	ctx := c.Request().Context()
	app, err := r.reviewHandler.Handle(ctx, appCmd.ReviewApplicationCommand{
		ApplicationID: appID,
		ReviewerID:    reviewerID,
		ReviewerRole:  entities.UserRole(roleStr),
		Action:        "reactivate",
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo reactivar la postulación.", err)
	}

	return c.JSON(http.StatusOK, app)
}

// @Tags Postulaciones docentes
// @Summary Eliminar admin/teacher-applications/{id}
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/teacher_application/teacher_application_router.go:Delete`.
// @ID delete_api_v1_admin_teacher_applications_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"message":{"type":"string"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/admin/teacher-applications/{id} [delete]
func (r *TeacherApplicationRouter) Delete(c *echo.Context) error {
	appID := c.Param("id")
	if appID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la postulación.")
	}

	reviewerID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)

	ctx := c.Request().Context()
	if err := r.deleteHandler.Handle(ctx, appCmd.DeleteApplicationCommand{
		ApplicationID: appID,
		ReviewerID:    reviewerID,
		ReviewerRole:  entities.UserRole(roleStr),
	}); err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo eliminar la postulación.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{"message": "Postulación eliminada correctamente."})
}
