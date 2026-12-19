package course

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	courseQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

// GetCourseDetail handles GET /api/v1/courses/:id.
// @Schema PublicCourseDTOForGetCoursesByIdResponse {"properties":{"access_tier":{"type":"string"},"author":{"$ref":"#/components/schemas/PublicAuthorDTO"},"category_id":{"nullable":true,"type":"string"},"category_name":{"nullable":true,"type":"string"},"cover_image_url":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"currency":{"type":"string"},"description":{"nullable":true,"type":"string"},"has_pending_draft":{"type":"boolean"},"id":{"type":"string"},"lessons":{"items":{"$ref":"#/components/schemas/PublicLessonDTOForGetCoursesByIdResponseLessons"},"nullable":true,"type":"array"},"lessons_count":{"type":"integer"},"level":{"type":"string"},"owner_type":{"type":"string"},"price_cents":{"type":"integer"},"slug":{"type":"string"},"sort_order":{"type":"integer"},"source_lang":{"type":"string"},"status":{"type":"string"},"target_lang":{"type":"string"},"title":{"type":"string"},"total_estimated_minutes":{"type":"integer"},"updated_at":{"format":"date-time","type":"string"},"words_count":{"type":"integer"}},"title":"PublicCourseDTOForGetCoursesByIdResponse","type":"object"}
// @Schema PublicLessonDTOForGetCoursesByIdResponseLessons {"properties":{"access_tier":{"type":"string"},"course_id":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"description":{"nullable":true,"type":"string"},"estimated_minutes":{"nullable":true,"type":"integer"},"id":{"type":"string"},"items":{"items":{},"nullable":true,"type":"array"},"linked_games_count":{"type":"integer"},"slug":{"type":"string"},"sort_order":{"type":"integer"},"status":{"type":"string"},"title":{"type":"string"},"updated_at":{"format":"date-time","type":"string"},"words_count":{"type":"integer"}},"title":"PublicLessonDTO","type":"object"}
// @Tags Cursos y revisión
// @Summary Consultar courses/{id}
// @Description Acceso: sesión Bearer requerida. Estudiante, docente, administrador o moderador. Implementación: `internal/interface/api/rest/routes/course/queries.go:GetCourseDetail`.
// @ID get_api_v1_courses_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}},{"name":"audit","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/PublicCourseDTOForGetCoursesByIdResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/courses/{id} [get]
func (r *CourseRouter) GetCourseDetail(c *echo.Context) error {
	courseID := c.Param("id")
	if courseID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador del curso.")
	}

	userID, role := requesterFromContext(c)
	ctx := c.Request().Context()
	course, err := r.getCourseDetailHandler.Handle(ctx, courseQuery.GetCourseDetailQuery{
		CourseID:      courseID,
		RequesterID:   userID,
		RequesterRole: role,
	})
	if err != nil {
		if errors.Is(err, courseQuery.ErrCourseAccessDenied) {
			if userID == "" {
				return response.Fail(c, http.StatusNotFound, "No se encontró el curso.")
			}
			return response.Fail(c, http.StatusForbidden, "No tienes permisos para ver este curso.")
		}
		return response.Fail(c, http.StatusNotFound, "No se encontró el curso.")
	}

	isOwner := access.EffectiveOwnerType(course) == entities.OwnerTypeTeacher && userID != "" && course.CreatedBy != nil && *course.CreatedBy == userID
	isAdmin := role == entities.RoleAdmin
	if role == entities.RoleInstructor && !isOwner {
		return response.Fail(c, http.StatusForbidden, "No tienes permisos para ver este curso.")
	}
	canAudit := isOwner || isAdmin || (role == entities.RoleModerator &&
		(course.Status == entities.ContentStatusInReview || access.EffectiveOwnerType(course) == entities.OwnerTypePlatform))
	auditMode := c.QueryParam("audit") == "1" || c.QueryParam("audit") == "true"

	if (course.Status != entities.ContentStatusPublished || auditMode) && canAudit {
		return c.JSON(http.StatusOK, toAuditCourseDTO(course))
	}

	if !isOwner && !isAdmin {
		err := r.contentPolicy.Authorize(ctx, course, nil, userID, role)
		if err != nil && !errors.Is(err, access.ErrContentDenied) {
			return response.Error(c, http.StatusInternalServerError, "No se pudo cargar el curso.", err)
		}
		return c.JSON(http.StatusOK, toPublicCourseDTO(course, err == nil))
	}

	return c.JSON(http.StatusOK, toPublicCourseDTO(course, true))
}

// GetTeacherCourseDetail handles GET /api/v1/teacher/courses/:id (private teacher-owned detail path).
// @Tags Cursos y revisión
// @Summary Consultar teacher/courses/{id}
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/course/queries.go:GetTeacherCourseDetail`.
// @ID get_api_v1_teacher_courses_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/CourseForPostCoursesResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/teacher/courses/{id} [get]
func (r *CourseRouter) GetTeacherCourseDetail(c *echo.Context) error {
	courseID := c.Param("id")
	if courseID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador del curso.")
	}

	userID, role := requesterFromContext(c)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	course, err := r.getCourseDetailHandler.Handle(c.Request().Context(), courseQuery.GetCourseDetailQuery{
		CourseID:      courseID,
		RequesterID:   userID,
		RequesterRole: role,
	})
	if err != nil {
		if errors.Is(err, courseQuery.ErrCourseAccessDenied) {
			return response.Fail(c, http.StatusForbidden, "No tienes permisos para ver este curso.")
		}
		return response.Fail(c, http.StatusNotFound, "No se encontró el curso.")
	}

	isOwner := access.EffectiveOwnerType(course) == entities.OwnerTypeTeacher && course.CreatedBy != nil && *course.CreatedBy == userID
	if !isOwner && role != entities.RoleAdmin {
		return response.Fail(c, http.StatusForbidden, "No tienes permisos para ver este curso.")
	}

	return c.JSON(http.StatusOK, course)
}

// ListTeacherCourses handles GET /api/v1/teacher/courses.
// @Tags Cursos y revisión
// @Summary Listar teacher/courses
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/course/queries.go:ListTeacherCourses`.
// @ID get_api_v1_teacher_courses
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"items":{"$ref":"#/components/schemas/CourseForGetAdminCoursesResponse"},"nullable":true,"type":"array"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/teacher/courses [get]
func (r *CourseRouter) ListTeacherCourses(c *echo.Context) error {
	userID, _ := requesterFromContext(c)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	courses, err := r.listTeacherCoursesHandler.Handle(c.Request().Context(), courseQuery.ListTeacherCoursesQuery{
		AuthorID: userID,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar tus cursos.", err)
	}

	return c.JSON(http.StatusOK, courses)
}

// ListPublicCourses handles GET /api/v1/courses (public catalog of published courses).
// @Schema PublicCourseDTOForGetCoursesResponse {"properties":{"access_tier":{"type":"string"},"author":{"$ref":"#/components/schemas/PublicAuthorDTO"},"category_id":{"nullable":true,"type":"string"},"category_name":{"nullable":true,"type":"string"},"cover_image_url":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"currency":{"type":"string"},"description":{"nullable":true,"type":"string"},"has_pending_draft":{"type":"boolean"},"id":{"type":"string"},"lessons":{"items":{"properties":{"access_tier":{},"course_id":{},"created_at":{},"description":{},"estimated_minutes":{},"id":{},"items":{},"linked_games_count":{},"slug":{},"sort_order":{},"status":{},"title":{},"updated_at":{},"words_count":{}},"title":"PublicLessonDTO","type":"object"},"nullable":true,"type":"array"},"lessons_count":{"type":"integer"},"level":{"type":"string"},"owner_type":{"type":"string"},"price_cents":{"type":"integer"},"slug":{"type":"string"},"sort_order":{"type":"integer"},"source_lang":{"type":"string"},"status":{"type":"string"},"target_lang":{"type":"string"},"title":{"type":"string"},"total_estimated_minutes":{"type":"integer"},"updated_at":{"format":"date-time","type":"string"},"words_count":{"type":"integer"}},"title":"PublicCourseDTOForGetCoursesResponse","type":"object"}
// @Schema PublicAuthorDTO {"nullable":true,"properties":{"avatar_url":{"nullable":true,"type":"string"},"bio":{"nullable":true,"type":"string"},"id":{"type":"string"},"name":{"type":"string"},"role":{"type":"string"},"specialty":{"nullable":true,"type":"string"}},"title":"PublicAuthorDTO","type":"object"}
// @Tags Cursos y revisión
// @Summary Listar courses
// @Description Acceso: sesión Bearer requerida. Administrador, moderador o estudiante. Implementación: `internal/interface/api/rest/routes/course/queries.go:ListPublicCourses`.
// @ID get_api_v1_courses
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"items":{"$ref":"#/components/schemas/PublicCourseDTOForGetCoursesResponse"},"nullable":true,"type":"array"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/courses [get]
func (r *CourseRouter) ListPublicCourses(c *echo.Context) error {
	courses, err := r.listPublishedCoursesHandler.Handle(c.Request().Context(), courseQuery.ListPublishedCoursesQuery{})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar el catálogo de cursos.", err)
	}

	publicCourses := make([]PublicCourseDTO, 0, len(courses))
	for _, item := range courses {
		publicCourses = append(publicCourses, ToPublicCourseDTO(&item))
	}

	return c.JSON(http.StatusOK, publicCourses)
}

// ListAdminCourses handles GET /api/v1/admin/courses (all courses across all authors).
// @Schema CourseForGetAdminCoursesResponse {"properties":{"access_tier":{"type":"string"},"author":{"$ref":"#/components/schemas/AdminCourseAuthor"},"category":{"$ref":"#/components/schemas/ContentCategoryForPostVaultCategoriesResponse"},"category_id":{"nullable":true,"type":"string"},"cover_image_url":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"created_by":{"nullable":true,"type":"string"},"currency":{"type":"string"},"description":{"nullable":true,"type":"string"},"has_pending_draft":{"type":"boolean"},"id":{"type":"string"},"lessons":{"items":{"$ref":"#/components/schemas/LessonForGetAdminCoursesResponseLessons"},"nullable":true,"type":"array"},"level":{"type":"string"},"origin_course_id":{"nullable":true,"type":"string"},"owner_type":{"type":"string"},"price_cents":{"type":"integer"},"slug":{"type":"string"},"sort_order":{"type":"integer"},"source_lang":{"type":"string"},"status":{"type":"string"},"target_lang":{"type":"string"},"title":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"CourseForGetAdminCoursesResponse","type":"object"}
// @Schema LessonForGetAdminCoursesResponseLessons {"properties":{"access_tier":{},"category":{},"category_id":{},"course":{},"course_id":{},"created_at":{},"description":{},"estimated_minutes":{},"id":{},"items":{},"origin_lesson_id":{},"slug":{},"sort_order":{},"status":{},"title":{},"updated_at":{}},"title":"LessonForGetAdminCoursesResponseLessons","type":"object"}
// @Tags Cursos y revisión
// @Summary Listar admin/courses
// @Description Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/course/queries.go:ListAdminCourses`.
// @ID get_api_v1_admin_courses
// @Security BearerAuth
// @Params [{"name":"status","in":"query","schema":{"type":"string"}},{"name":"owner_type","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"items":{"$ref":"#/components/schemas/CourseForGetAdminCoursesResponse"},"nullable":true,"type":"array"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/courses [get]
func (r *CourseRouter) ListAdminCourses(c *echo.Context) error {
	status := entities.ContentStatus(c.QueryParam("status"))
	switch status {
	case "", entities.ContentStatusDraft, entities.ContentStatusInReview,
		entities.ContentStatusPublished, entities.ContentStatusArchived:
	default:
		return response.Fail(c, http.StatusBadRequest, "El estado de curso solicitado no es válido.")
	}
	ownerType := entities.OwnerType(c.QueryParam("owner_type"))
	if ownerType != "" && !ownerType.IsValid() {
		return response.Fail(c, http.StatusBadRequest, "El tipo de propietario solicitado no es válido.")
	}
	courses, err := r.listAdminCoursesHandler.Handle(c.Request().Context(), courseQuery.ListAdminCoursesQuery{
		Status:    status,
		OwnerType: ownerType,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar la lista administrativa de cursos.", err)
	}

	return c.JSON(http.StatusOK, courses)
}
