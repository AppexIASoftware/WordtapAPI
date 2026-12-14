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
