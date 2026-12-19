package course

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type CourseReviewRouter struct {
	submit       *commands.SubmitCourseReviewHandler
	withdraw     *commands.WithdrawCourseReviewHandler
	review       *commands.ReviewCourseHandler
	pending      *queries.ListCourseReviewsHandler
	history      *queries.ListTeacherCourseReviewsHandler
	adminHistory *queries.ListReviewHistoryHandler
	auditRepo    domainRepo.AuditRepository
}

func NewCourseReviewRouter(submit *commands.SubmitCourseReviewHandler, withdraw *commands.WithdrawCourseReviewHandler, review *commands.ReviewCourseHandler, pending *queries.ListCourseReviewsHandler, history *queries.ListTeacherCourseReviewsHandler, adminHistory *queries.ListReviewHistoryHandler) *CourseReviewRouter {
	return &CourseReviewRouter{submit: submit, withdraw: withdraw, review: review, pending: pending, history: history, adminHistory: adminHistory}
}

// WithAuditRepo attaches an optional AuditRepository to persist review decisions in audit_logs.
func (r *CourseReviewRouter) WithAuditRepo(repo domainRepo.AuditRepository) *CourseReviewRouter {
	r.auditRepo = repo
	return r
}

func (r *CourseReviewRouter) recordAudit(ctx context.Context, actorID, ip, action, entityID string, payload map[string]any) {
	if r.auditRepo == nil {
		return
	}
	raw, _ := json.Marshal(payload)
	var actorPtr, idPtr, ipPtr *string
	if strings.TrimSpace(actorID) != "" {
		actorPtr = &actorID
	}
	if strings.TrimSpace(entityID) != "" {
		idPtr = &entityID
	}
	if strings.TrimSpace(ip) != "" {
		ipPtr = &ip
	}
	_ = r.auditRepo.CreateAuditLog(ctx, &entities.AuditLog{
		ActorUserID: actorPtr,
		Action:      action,
		EntityType:  "course",
		EntityID:    idPtr,
		Changes:     string(raw),
		IPAddress:   ipPtr,
	})
}

func (r *CourseReviewRouter) RegisterRoutes(v1 *echo.Group, auth echo.MiddlewareFunc, teacher echo.MiddlewareFunc, admin echo.MiddlewareFunc) {
	v1.POST("/courses/:id/submit-review", r.Submit, auth, teacher)
	v1.POST("/courses/:id/withdraw-review", r.Withdraw, auth, teacher)
	v1.POST("/teacher/course-reviews/:id/withdraw", r.Withdraw, auth, teacher)
	v1.GET("/teacher/course-reviews", r.History, auth, teacher)
	v1.GET("/admin/course-reviews", r.Pending, auth, admin)
	v1.GET("/admin/course-reviews/history", r.AdminHistory, auth, admin)
	v1.POST("/admin/course-reviews/:id/decision", r.Decide, auth, admin)
	v1.POST("/admin/courses/:id/suspend-review", r.SuspendToReview, auth, admin)
}

// @Tags Cursos y revisión
// @Summary Suspender admin/courses/{id}/suspend-review
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/course/course_review_router.go:SuspendToReview`.
// @ID post_api_v1_admin_courses_id_suspend_review
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @RequestDTO SubmitCourseReviewRequestBody optional
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/CourseForPostCoursesResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/admin/courses/{id}/suspend-review [post]
func (r *CourseReviewRouter) SuspendToReview(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	role, _ := c.Get("user_role").(string)
	var body SubmitCourseReviewRequestBody
	_ = c.Bind(&body)
	result, err := r.submit.Handle(c.Request().Context(), commands.SubmitCourseReviewCommand{
		CourseID:      c.Param("id"),
		RequesterID:   userID,
		RequesterRole: entities.UserRole(role),
		ChangeSummary: body.ChangeSummary,
	})
	if err != nil {
		return response.Fail(c, http.StatusBadRequest, err.Error())
	}
	r.recordAudit(c.Request().Context(), userID, c.RealIP(), "COURSE_SUSPEND_REVIEW", c.Param("id"), map[string]any{
		"summary":        "Suspendió publicación del curso y lo devolvió a revisión",
		"change_summary": body.ChangeSummary,
	})
	return c.JSON(http.StatusOK, result)
}

// @Tags Cursos y revisión
// @Summary Operar sobre admin/course-reviews/history
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/course/course_review_router.go:AdminHistory`.
// @ID get_api_v1_admin_course_reviews_history
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"items":{"$ref":"#/components/schemas/CourseReviewRequestForGetAdminCourseReviewsResponse"},"nullable":true,"type":"array"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/course-reviews/history [get]
func (r *CourseReviewRouter) AdminHistory(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	role, _ := c.Get("user_role").(string)
	if userID == "" || (entities.UserRole(role) != entities.RoleAdmin && entities.UserRole(role) != entities.RoleModerator) {
		return response.Fail(c, http.StatusForbidden, "No tienes permisos para ver el historial de revisiones.")
	}
	items, err := r.adminHistory.Handle(c.Request().Context(), queries.ListCourseReviewsQuery{RequesterID: userID, RequesterRole: entities.UserRole(role)})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar el historial de revisiones.", err)
	}
	return c.JSON(http.StatusOK, items)
}

type SubmitCourseReviewRequestBody struct {
	ChangeSummary *string `json:"change_summary"`
}

// @Tags Cursos y revisión
// @Summary Enviar courses/{id}/submit-review
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/course/course_review_router.go:Submit`.
// @ID post_api_v1_courses_id_submit_review
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @RequestDTO SubmitCourseReviewRequestBody optional
// @Responses {"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/CourseForPostCoursesResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/courses/{id}/submit-review [post]
func (r *CourseReviewRouter) Submit(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	role, _ := c.Get("user_role").(string)
	var body SubmitCourseReviewRequestBody
	_ = c.Bind(&body)
	result, err := r.submit.Handle(c.Request().Context(), commands.SubmitCourseReviewCommand{
		CourseID:      c.Param("id"),
		RequesterID:   userID,
		RequesterRole: entities.UserRole(role),
		ChangeSummary: body.ChangeSummary,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo enviar el curso a revisión.", err)
	}
	return c.JSON(http.StatusCreated, result)
}

// @Tags Cursos y revisión
// @Summary Retirar courses/{id}/withdraw-review
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/course/course_review_router.go:Withdraw`.
// @ID post_api_v1_courses_id_withdraw_review
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/CourseReviewRequestForPostCoursesByIdWithdrawReviewResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/courses/{id}/withdraw-review [post]
// @Tags Cursos y revisión
// @Summary Retirar teacher/course-reviews/{id}/withdraw
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/course/course_review_router.go:Withdraw`.
// @ID post_api_v1_teacher_course_reviews_id_withdraw
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/CourseReviewRequestForPostCoursesByIdWithdrawReviewResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/teacher/course-reviews/{id}/withdraw [post]
func (r *CourseReviewRouter) Withdraw(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	role, _ := c.Get("user_role").(string)
	result, err := r.withdraw.Handle(c.Request().Context(), commands.WithdrawCourseReviewCommand{
		ID:            c.Param("id"),
		RequesterID:   userID,
		RequesterRole: entities.UserRole(role),
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo retirar el curso de revisión.", err)
	}
	return c.JSON(http.StatusOK, result)
}

// @Schema CourseReviewRequestForGetAdminCourseReviewsResponse {"properties":{"change_summary":{"nullable":true,"type":"string"},"course":{"$ref":"#/components/schemas/CourseForGetAdminCourseReviewsResponseCourse"},"course_id":{"type":"string"},"diff_summary":{"type":"string"},"draft_course_id":{"nullable":true,"type":"string"},"feedback_notes":{"nullable":true,"type":"string"},"id":{"type":"string"},"instructor":{"$ref":"#/components/schemas/AdminCourseAuthor"},"instructor_id":{"type":"string"},"reviewed_at":{"format":"date-time","nullable":true,"type":"string"},"reviewer_admin":{"$ref":"#/components/schemas/AdminCourseAuthor"},"reviewer_admin_id":{"nullable":true,"type":"string"},"status":{"type":"string"},"submitted_at":{"format":"date-time","type":"string"}},"title":"CourseReviewRequestForGetAdminCourseReviewsResponse","type":"object"}
// @Tags Cursos y revisión
// @Summary Operar sobre admin/course-reviews
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/course/course_review_router.go:Pending`.
// @ID get_api_v1_admin_course_reviews
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"items":{"$ref":"#/components/schemas/CourseReviewRequestForGetAdminCourseReviewsResponse"},"nullable":true,"type":"array"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/admin/course-reviews [get]
func (r *CourseReviewRouter) Pending(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	role, _ := c.Get("user_role").(string)
	items, err := r.pending.Handle(c.Request().Context(), queries.ListCourseReviewsQuery{RequesterID: userID, RequesterRole: entities.UserRole(role)})
	if err != nil {
		return response.Error(c, http.StatusForbidden, "No tienes permisos para ver las revisiones pendientes.", err)
	}
	return c.JSON(http.StatusOK, items)
}

// @Tags Cursos y revisión
// @Summary Operar sobre teacher/course-reviews
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/course/course_review_router.go:History`.
// @ID get_api_v1_teacher_course_reviews
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"items":{"$ref":"#/components/schemas/CourseReviewRequestForGetAdminCourseReviewsResponse"},"nullable":true,"type":"array"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/teacher/course-reviews [get]
func (r *CourseReviewRouter) History(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	role, _ := c.Get("user_role").(string)
	items, err := r.history.Handle(c.Request().Context(), queries.ListTeacherCourseReviewsQuery{InstructorID: userID, RequesterID: userID, RequesterRole: entities.UserRole(role)})
	if err != nil {
		return response.Error(c, http.StatusForbidden, "No tienes permisos para ver tu historial de revisiones.", err)
	}
	return c.JSON(http.StatusOK, items)
}

type CourseReviewDecisionRequest struct {
	Status        entities.CourseReviewStatus `json:"status"`
	FeedbackNotes *string                     `json:"feedback_notes"`
}

// @Schema CourseReviewRequestForPostCoursesByIdWithdrawReviewResponse {"nullable":true,"properties":{"change_summary":{"nullable":true,"type":"string"},"course":{"$ref":"#/components/schemas/CourseForPostCoursesByCourseIdLessonsResponseCourse"},"course_id":{"type":"string"},"diff_summary":{"type":"string"},"draft_course_id":{"nullable":true,"type":"string"},"feedback_notes":{"nullable":true,"type":"string"},"id":{"type":"string"},"instructor":{"$ref":"#/components/schemas/CurrentAccountUser"},"instructor_id":{"type":"string"},"reviewed_at":{"format":"date-time","nullable":true,"type":"string"},"reviewer_admin":{"$ref":"#/components/schemas/CurrentAccountUser"},"reviewer_admin_id":{"nullable":true,"type":"string"},"status":{"type":"string"},"submitted_at":{"format":"date-time","type":"string"}},"title":"CourseReviewRequestForPostCoursesByIdWithdrawReviewResponse","type":"object"}
// @Schema CourseForPostCoursesByCourseIdLessonsResponseCourse {"nullable":true,"properties":{"access_tier":{"type":"string"},"author":{"$ref":"#/components/schemas/AdminCourseAuthor"},"category":{"$ref":"#/components/schemas/ContentCategoryForPostVaultCategoriesResponse"},"category_id":{"nullable":true,"type":"string"},"cover_image_url":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"created_by":{"nullable":true,"type":"string"},"currency":{"type":"string"},"description":{"nullable":true,"type":"string"},"has_pending_draft":{"type":"boolean"},"id":{"type":"string"},"lessons":{"items":{"$ref":"#/components/schemas/LessonForGetAdminCoursesResponseLessons"},"nullable":true,"type":"array"},"level":{"type":"string"},"origin_course_id":{"nullable":true,"type":"string"},"owner_type":{"type":"string"},"price_cents":{"type":"integer"},"slug":{"type":"string"},"sort_order":{"type":"integer"},"source_lang":{"type":"string"},"status":{"type":"string"},"target_lang":{"type":"string"},"title":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"CourseForPostCoursesByCourseIdLessonsResponseCourse","type":"object"}
// @Tags Cursos y revisión
// @Summary Resolver admin/course-reviews/{id}/decision
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/course/course_review_router.go:Decide`.
// @ID post_api_v1_admin_course_reviews_id_decision
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Request {"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"status":{},"feedback_notes":{"type":"string","nullable":true}}}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/CourseReviewRequestForPostCoursesByIdWithdrawReviewResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/admin/course-reviews/{id}/decision [post]
func (r *CourseReviewRouter) Decide(c *echo.Context) error {
	var body CourseReviewDecisionRequest
	if err := c.Bind(&body); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}
	userID, _ := c.Get("user_id").(string)
	role, _ := c.Get("user_role").(string)
	result, err := r.review.Handle(c.Request().Context(), commands.ReviewCourseCommand{ReviewID: c.Param("id"), ReviewerID: userID, ReviewerRole: entities.UserRole(role), Status: body.Status, FeedbackNotes: body.FeedbackNotes})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo registrar la decisión de revisión.", err)
	}
	r.recordAudit(c.Request().Context(), userID, c.RealIP(), "COURSE_"+strings.ToUpper(string(body.Status)), c.Param("id"), map[string]any{
		"summary":        "Emitió dictamen de revisión curricular",
		"status":         body.Status,
		"feedback_notes": body.FeedbackNotes,
	})
	return c.JSON(http.StatusOK, result)
}
