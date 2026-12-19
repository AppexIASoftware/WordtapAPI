package audit

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	auditCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/audit/commands"
	auditQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/audit/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

// actorRole reads the authenticated user's role from the request context.
func actorRole(c *echo.Context) entities.UserRole {
	role, _ := c.Get("user_role").(string)
	return entities.UserRole(strings.ToLower(strings.TrimSpace(role)))
}

// AuditRouter exposes admin audit log and content report triage endpoints.
type AuditRouter struct {
	listLogs      *auditQuery.ListAuditLogsHandler
	listReports   *auditQuery.ListContentReportsHandler
	decideReport  *auditCmd.DecideContentReportHandler
	createReport  *auditCmd.CreateContentReportHandler
}

// NewAuditRouter creates a new AuditRouter.
func NewAuditRouter(
	listLogs *auditQuery.ListAuditLogsHandler,
	listReports *auditQuery.ListContentReportsHandler,
	decideReport *auditCmd.DecideContentReportHandler,
	createReport *auditCmd.CreateContentReportHandler,
) *AuditRouter {
	return &AuditRouter{
		listLogs:     listLogs,
		listReports:  listReports,
		decideReport: decideReport,
		createReport: createReport,
	}
}

// RegisterRoutes mounts audit & content report endpoints on v1.
func (r *AuditRouter) RegisterRoutes(v1 *echo.Group, authRequired, adminOrModerator echo.MiddlewareFunc) {
	v1.GET("/admin/audit-logs", r.ListLogs, authRequired, adminOrModerator)
	v1.GET("/admin/content-reports", r.ListReports, authRequired, adminOrModerator)
	v1.POST("/admin/content-reports/:id/decision", r.DecideReport, authRequired, adminOrModerator)
	v1.POST("/content-reports", r.CreateReport, authRequired)
	// Teacher inbox: scoped to the instructor's own courses, games, and classrooms (ownership gate in the decide handler).
	v1.GET("/teacher/content-reports", r.ListTeacherReports, authRequired)
	v1.POST("/teacher/content-reports/:id/decision", r.DecideReport, authRequired)
}

// @Schema AuditLog {"properties":{"action":{"type":"string"},"actor_user":{"$ref":"#/components/schemas/TeacherVaultAuthor"},"actor_user_id":{"nullable":true,"type":"string"},"changes":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"entity_id":{"nullable":true,"type":"string"},"entity_type":{"type":"string"},"id":{"type":"string"},"ip_address":{"nullable":true,"type":"string"}},"title":"AuditLog","type":"object"}
// @Schema AuditSummary {"properties":{"approvals_this_month":{"type":"integer"},"distinct_ips":{"type":"integer"},"events_today":{"type":"integer"},"open_reports":{"type":"integer"},"resolved_today_reports":{"type":"integer"},"reviewing_reports":{"type":"integer"},"total_events":{"type":"integer"},"total_reports":{"type":"integer"}},"title":"AuditSummary","type":"object"}
// @Tags Auditoría y reportes
// @Summary Listar admin/audit-logs
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/audit/audit_router.go:ListLogs`.
// @ID get_api_v1_admin_audit_logs
// @Security BearerAuth
// @Params [{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"offset","in":"query","schema":{"type":"integer"}},{"name":"cat","in":"query","schema":{"type":"string"}},{"name":"q","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"items":{"items":{"$ref":"#/components/schemas/AuditLog"},"nullable":true,"type":"array"},"summary":{"$ref":"#/components/schemas/AuditSummary"},"total":{"type":"integer"}},"title":"ListAuditLogsResult","type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/audit-logs [get]
func (r *AuditRouter) ListLogs(c *echo.Context) error {
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	offset, _ := strconv.Atoi(c.QueryParam("offset"))
	res, err := r.listLogs.Handle(c.Request().Context(), repositories.AuditLogFilter{
		Category: c.QueryParam("cat"),
		Query:    c.QueryParam("q"),
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar la bitácora de auditoría.", err)
	}
	return c.JSON(http.StatusOK, res)
}

// @Schema ContentReportForGetAdminContentReportsResponse {"properties":{"classroom":{"$ref":"#/components/schemas/ClassroomForGetAdminContentReportsResponseClassroom"},"classroom_id":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"description":{"nullable":true,"type":"string"},"game":{"$ref":"#/components/schemas/TeacherGameForGetAdminContentReportsResponseGame"},"game_id":{"nullable":true,"type":"string"},"game_question_id":{"nullable":true,"type":"string"},"id":{"type":"string"},"lesson":{"$ref":"#/components/schemas/LessonForGetAdminContentReportsResponseLesson"},"lesson_id":{"nullable":true,"type":"string"},"reason":{"type":"string"},"reporter_user":{"$ref":"#/components/schemas/TeacherVaultAuthor"},"reporter_user_id":{"nullable":true,"type":"string"},"resolved_at":{"format":"date-time","nullable":true,"type":"string"},"resolved_by":{"nullable":true,"type":"string"},"status":{"type":"string"}},"title":"ContentReportForGetAdminContentReportsResponse","type":"object"}
// @Schema TeacherGameForGetAdminContentReportsResponseGame {"nullable":true,"properties":{"access_tier":{},"allowed_mistakes":{},"assigned_classroom_ids":{},"assigned_course_ids":{},"audience_scope":{},"base_archetype":{},"category":{},"category_id":{},"completed":{},"completed_stars":{},"completions_count":{},"course":{},"course_id":{},"created_at":{},"custom_words_json":{},"description":{},"has_progress":{},"id":{},"is_active":{},"is_global":{},"is_published_standalone":{},"item_count":{},"level":{},"owner_type":{},"reward_xp":{},"sort_order":{},"source_id":{},"source_type":{},"teacher":{},"teacher_id":{},"time_limit_seconds":{},"title":{},"updated_at":{},"usage_count":{}},"title":"TeacherGameForGetAdminContentReportsResponseGame","type":"object"}
// @Schema LessonForGetAdminContentReportsResponseLesson {"nullable":true,"properties":{"access_tier":{},"category":{},"category_id":{},"course":{},"course_id":{},"created_at":{},"description":{},"estimated_minutes":{},"id":{},"items":{},"origin_lesson_id":{},"slug":{},"sort_order":{},"status":{},"title":{},"updated_at":{}},"title":"LessonForGetAdminContentReportsResponseLesson","type":"object"}
// @Tags Auditoría y reportes
// @Summary Listar admin/content-reports
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/audit/audit_router.go:ListReports`.
// @ID get_api_v1_admin_content_reports
// @Security BearerAuth
// @Params [{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"offset","in":"query","schema":{"type":"integer"}},{"name":"status","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"items":{"items":{"$ref":"#/components/schemas/ContentReportForGetAdminContentReportsResponse"},"nullable":true,"type":"array"},"total":{"type":"integer"}},"title":"ListContentReportsResult","type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/content-reports [get]
func (r *AuditRouter) ListReports(c *echo.Context) error {
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	offset, _ := strconv.Atoi(c.QueryParam("offset"))
	res, err := r.listReports.Handle(c.Request().Context(), c.QueryParam("status"), limit, offset, repositories.ContentReportScopePlatform, "")
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar los reportes de contenido.", err)
	}
	return c.JSON(http.StatusOK, res)
}

// ListTeacherReports returns only reports on the authenticated instructor's own content.
// @Tags Auditoría y reportes
// @Summary Listar teacher/content-reports
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/audit/audit_router.go:ListTeacherReports`.
// @ID get_api_v1_teacher_content_reports
// @Security BearerAuth
// @Params [{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"offset","in":"query","schema":{"type":"integer"}},{"name":"status","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"items":{"items":{"$ref":"#/components/schemas/ContentReportForGetAdminContentReportsResponse"},"nullable":true,"type":"array"},"total":{"type":"integer"}},"title":"ListContentReportsResult","type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher/content-reports [get]
func (r *AuditRouter) ListTeacherReports(c *echo.Context) error {
	if actorRole(c) != entities.RoleInstructor {
		return response.Fail(c, http.StatusForbidden, "No tienes permisos para realizar esta acción.")
	}
	userID, _ := c.Get("user_id").(string)

	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	offset, _ := strconv.Atoi(c.QueryParam("offset"))
	res, err := r.listReports.Handle(c.Request().Context(), c.QueryParam("status"), limit, offset, repositories.ContentReportScopeTeacher, userID)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar los reportes.", err)
	}
	return c.JSON(http.StatusOK, res)
}

type decideReportBody struct {
	Status string `json:"status"`
}

// @Schema ContentReportForPostContentReportsResponse {"nullable":true,"properties":{"classroom":{"$ref":"#/components/schemas/ClassroomForPostAdminContentReportsByIdDecisionResponseClassroom"},"classroom_id":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"description":{"nullable":true,"type":"string"},"game":{"$ref":"#/components/schemas/TeacherGameForPostLessonsByIdGamesCreateResponse"},"game_id":{"nullable":true,"type":"string"},"game_question_id":{"nullable":true,"type":"string"},"id":{"type":"string"},"lesson":{"$ref":"#/components/schemas/LessonForPostLessonsByIdItemsResponseLesson"},"lesson_id":{"nullable":true,"type":"string"},"reason":{"type":"string"},"reporter_user":{"$ref":"#/components/schemas/CurrentAccountUser"},"reporter_user_id":{"nullable":true,"type":"string"},"resolved_at":{"format":"date-time","nullable":true,"type":"string"},"resolved_by":{"nullable":true,"type":"string"},"status":{"type":"string"}},"title":"ContentReportForPostContentReportsResponse","type":"object"}
// @Schema ClassroomForPostAdminContentReportsByIdDecisionResponseClassroom {"nullable":true,"properties":{"active_games":{"nullable":true,"type":"string"},"assigned_courses":{"nullable":true,"type":"string"},"assigned_lessons":{"nullable":true,"type":"string"},"auto_reinforce_cooldown_hours":{"type":"integer"},"auto_reinforce_enabled":{"type":"boolean"},"auto_reinforce_game_key":{"type":"string"},"auto_reinforce_last_run_at":{"format":"date-time","nullable":true,"type":"string"},"auto_reinforce_min_fail":{"type":"integer"},"code":{"type":"string"},"course":{"$ref":"#/components/schemas/CourseForGetAdminCourseReviewsResponseCourse"},"course_id":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"description":{"nullable":true,"type":"string"},"enrollments":{"items":{"properties":{"accuracy_pct":{},"classroom":{},"classroom_id":{},"enrolled_at":{},"id":{},"last_active_at":{},"streak_days":{},"student":{},"student_id":{},"words_mastered":{}},"title":"ClassroomEnrollment","type":"object"},"nullable":true,"type":"array"},"id":{"type":"string"},"is_active":{"type":"boolean"},"level":{"type":"string"},"name":{"type":"string"},"stumbles":{"items":{"properties":{"affected_students":{},"classroom":{},"classroom_id":{},"course_id":{},"course_title":{},"created_at":{},"fail_rate":{},"grammar_type":{},"id":{},"item_id":{},"item_kind":{},"notes":{},"term":{},"total_attempts":{},"translation":{},"updated_at":{}},"title":"StudentStumble","type":"object"},"nullable":true,"type":"array"},"teacher":{"$ref":"#/components/schemas/AdminCourseAuthor"},"teacher_id":{"type":"string"},"updated_at":{"format":"date-time","type":"string"},"weekly_goal_words":{"type":"integer"}},"title":"ClassroomForPostAdminContentReportsByIdDecisionResponseClassroom","type":"object"}
// @Schema LessonForPostLessonsByIdItemsResponseLesson {"nullable":true,"properties":{"access_tier":{"type":"string"},"category":{"$ref":"#/components/schemas/ContentCategoryForPostVaultCategoriesResponse"},"category_id":{"nullable":true,"type":"string"},"course":{"$ref":"#/components/schemas/CourseForGetAdminCourseReviewsResponseCourse"},"course_id":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"description":{"nullable":true,"type":"string"},"estimated_minutes":{"nullable":true,"type":"integer"},"id":{"type":"string"},"items":{"items":{"properties":{"content_bank_item":{},"content_bank_item_id":{},"content_text":{},"id":{},"is_required":{},"item_type":{},"lesson":{},"lesson_id":{},"origin_item_id":{},"sort_order":{}},"title":"LessonItem","type":"object"},"nullable":true,"type":"array"},"origin_lesson_id":{"nullable":true,"type":"string"},"slug":{"type":"string"},"sort_order":{"type":"integer"},"status":{"type":"string"},"title":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"LessonForPostLessonsByIdItemsResponseLesson","type":"object"}
// @Tags Auditoría y reportes
// @Summary Resolver admin/content-reports/{id}/decision
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/audit/audit_router.go:DecideReport`.
// @ID post_api_v1_admin_content_reports_id_decision
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @RequestDTO decideReportBody required
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/ContentReportForPostContentReportsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"404":{"description":"Recurso no encontrado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno."}}
// @Router /api/v1/admin/content-reports/{id}/decision [post]
// @Tags Auditoría y reportes
// @Summary Resolver teacher/content-reports/{id}/decision
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/audit/audit_router.go:DecideReport`.
// @ID post_api_v1_teacher_content_reports_id_decision
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @RequestDTO decideReportBody required
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/ContentReportForPostContentReportsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"404":{"description":"Recurso no encontrado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno."}}
// @Router /api/v1/teacher/content-reports/{id}/decision [post]
func (r *AuditRouter) DecideReport(c *echo.Context) error {
	var body decideReportBody
	if err := c.Bind(&body); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}
	userID, _ := c.Get("user_id").(string)
	updated, err := r.decideReport.Handle(c.Request().Context(), auditCmd.DecideContentReportInput{
		ReportID:    c.Param("id"),
		Status:      body.Status,
		ActorUserID: userID,
		ActorRole:   string(actorRole(c)),
		IPAddress:   c.RealIP(),
	})
	if err != nil {
		// Solo los errores conocidos exponen su mensaje curado; el resto se
		// registra en el servidor y el cliente recibe un genérico (sin filtrar SQL).
		statusCode := http.StatusInternalServerError
		message := "No se pudo actualizar el reporte."
		switch {
		case errors.Is(err, auditCmd.ErrReportNotFound):
			statusCode, message = http.StatusNotFound, err.Error()
		case errors.Is(err, auditCmd.ErrReportForbidden):
			statusCode, message = http.StatusForbidden, err.Error()
		case errors.Is(err, auditCmd.ErrInvalidReportStatus):
			statusCode, message = http.StatusBadRequest, err.Error()
		}
		return response.Error(c, statusCode, message, err)
	}
	return c.JSON(http.StatusOK, updated)
}

type createReportBody struct {
	LessonID       *string `json:"lesson_id"`
	GameQuestionID *string `json:"game_question_id"`
	GameID         *string `json:"game_id"`
	ClassroomID    *string `json:"classroom_id"`
	Reason         string  `json:"reason"`
	Description    *string `json:"description"`
}

// @Schema PostContentReportsRequest {"type":"object","properties":{"lesson_id":{"type":"string","nullable":true},"game_question_id":{"type":"string","nullable":true},"game_id":{"type":"string","nullable":true},"classroom_id":{"type":"string","nullable":true},"reason":{"type":"string"},"description":{"type":"string","nullable":true}}}
// @Tags Auditoría y reportes
// @Summary Crear content-reports
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/audit/audit_router.go:CreateReport`.
// @ID post_api_v1_content_reports
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostContentReportsRequest"}}}}
// @Responses {"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/ContentReportForPostContentReportsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno."}}
// @Router /api/v1/content-reports [post]
func (r *AuditRouter) CreateReport(c *echo.Context) error {
	var body createReportBody
	if err := c.Bind(&body); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}
	userID, _ := c.Get("user_id").(string)
	created, err := r.createReport.Handle(c.Request().Context(), auditCmd.CreateContentReportInput{
		ReporterUserID: userID,
		LessonID:       body.LessonID,
		GameQuestionID: body.GameQuestionID,
		GameID:         body.GameID,
		ClassroomID:    body.ClassroomID,
		Reason:         body.Reason,
		Description:    body.Description,
	})
	if err != nil {
		statusCode := http.StatusInternalServerError
		message := "No se pudo enviar el reporte."
		if errors.Is(err, auditCmd.ErrReportReasonRequired) || errors.Is(err, auditCmd.ErrReportDescriptionRequired) {
			statusCode, message = http.StatusBadRequest, err.Error()
		}
		return response.Error(c, statusCode, message, err)
	}
	return c.JSON(http.StatusCreated, created)
}
