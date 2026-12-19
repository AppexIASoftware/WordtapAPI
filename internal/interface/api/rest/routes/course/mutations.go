package course

import (
	"net/http"

	"github.com/labstack/echo/v5"

	courseCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type CreateCourseRequest struct {
	Title         string  `json:"title"`
	Description   *string `json:"description"`
	Level         string  `json:"level"`
	CategoryID    *string `json:"category_id"`
	AccessTier    string  `json:"access_tier"`
	PriceCents    *int    `json:"price_cents"`
	SourceLang    string  `json:"source_lang"`
	TargetLang    string  `json:"target_lang"`
	CoverImageURL *string `json:"cover_image_url"`
}

type UpdateCourseRequest struct {
	Title         *string                 `json:"title"`
	Description   *string                 `json:"description"`
	Level         *string                 `json:"level"`
	CategoryID    entities.OptionalString `json:"category_id"`
	AccessTier    *string                 `json:"access_tier"`
	PriceCents    *int                    `json:"price_cents"`
	Status        *string                 `json:"status"`
	SortOrder     *int                    `json:"sort_order"`
	CoverImageURL *string                 `json:"cover_image_url"`
	ChangeSummary *string                 `json:"change_summary"`
}

// CreateCourse handles POST /api/v1/courses.
// @Schema CourseForPostCoursesResponse {"nullable":true,"properties":{"access_tier":{"type":"string"},"author":{"$ref":"#/components/schemas/CurrentAccountUser"},"category":{"$ref":"#/components/schemas/ContentCategoryForPostVaultCategoriesResponse"},"category_id":{"nullable":true,"type":"string"},"cover_image_url":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"created_by":{"nullable":true,"type":"string"},"currency":{"type":"string"},"description":{"nullable":true,"type":"string"},"has_pending_draft":{"type":"boolean"},"id":{"type":"string"},"lessons":{"items":{"$ref":"#/components/schemas/LessonForPostAdminCoursesByIdSuspendReviewResponseLessons"},"nullable":true,"type":"array"},"level":{"type":"string"},"origin_course_id":{"nullable":true,"type":"string"},"owner_type":{"type":"string"},"price_cents":{"type":"integer"},"slug":{"type":"string"},"sort_order":{"type":"integer"},"source_lang":{"type":"string"},"status":{"type":"string"},"target_lang":{"type":"string"},"title":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"CourseForPostCoursesResponse","type":"object"}
// @Schema PostCoursesRequest {"type":"object","properties":{"title":{"type":"string"},"description":{"type":"string","nullable":true},"level":{"type":"string"},"category_id":{"type":"string","nullable":true},"access_tier":{"type":"string"},"price_cents":{"type":"integer","nullable":true},"source_lang":{"type":"string"},"target_lang":{"type":"string"},"cover_image_url":{"type":"string","nullable":true}}}
// @Schema LessonForPostAdminCoursesByIdSuspendReviewResponseLessons {"properties":{"access_tier":{"type":"string"},"category":{"nullable":true,"properties":{"created_at":{},"description":{},"id":{},"is_active":{},"name":{},"slug":{}},"title":"ContentCategory","type":"object"},"category_id":{"nullable":true,"type":"string"},"course":{"$ref":"#/components/schemas/CourseForPostClassroomsJoinResponseClassroomCourse"},"course_id":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"description":{"nullable":true,"type":"string"},"estimated_minutes":{"nullable":true,"type":"integer"},"id":{"type":"string"},"items":{"items":{},"nullable":true,"type":"array"},"origin_lesson_id":{"nullable":true,"type":"string"},"slug":{"type":"string"},"sort_order":{"type":"integer"},"status":{"type":"string"},"title":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"LessonForPostAdminCoursesByIdSuspendReviewResponseLessons","type":"object"}
// @Tags Cursos y revisión
// @Summary Crear courses
// @Description Acceso: sesión Bearer requerida. Docente, administrador o moderador. Implementación: `internal/interface/api/rest/routes/course/mutations.go:CreateCourse`.
// @ID post_api_v1_courses
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostCoursesRequest"}}}}
// @Responses {"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/CourseForPostCoursesResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/courses [post]
func (r *CourseRouter) CreateCourse(c *echo.Context) error {
	userID, role := requesterFromContext(c)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	var req CreateCourseRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	ownerType := entities.OwnerTypeTeacher
	if role == entities.RoleAdmin || role == entities.RoleModerator {
		ownerType = entities.OwnerTypePlatform
	}

	priceCentsVal := 0
	if req.PriceCents != nil {
		priceCentsVal = *req.PriceCents
	}
	course, err := r.createCourseHandler.Handle(c.Request().Context(), courseCmd.CreateCourseCommand{
		Title:         req.Title,
		Description:   req.Description,
		Level:         req.Level,
		CategoryID:    req.CategoryID,
		AccessTier:    entities.AccessTier(req.AccessTier),
		PriceCents:    priceCentsVal,
		SourceLang:    req.SourceLang,
		TargetLang:    req.TargetLang,
		CoverImageURL: req.CoverImageURL,
		AuthorID:      userID,
		OwnerType:     ownerType,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo crear el curso.", err)
	}

	return c.JSON(http.StatusCreated, course)
}

// UpdateCourse handles PUT /api/v1/courses/:id.
// @Schema PutCoursesByIdRequest {"type":"object","properties":{"title":{"type":"string","nullable":true},"description":{"type":"string","nullable":true},"level":{"type":"string","nullable":true},"category_id":{"type":"object"},"access_tier":{"type":"string","nullable":true},"price_cents":{"type":"integer","nullable":true},"status":{"type":"string","nullable":true},"sort_order":{"type":"integer","nullable":true},"cover_image_url":{"type":"string","nullable":true},"change_summary":{"type":"string","nullable":true}}}
// @Tags Cursos y revisión
// @Summary Actualizar courses/{id}
// @Description Acceso: sesión Bearer requerida. Docente, administrador o moderador. Implementación: `internal/interface/api/rest/routes/course/mutations.go:UpdateCourse`.
// @ID put_api_v1_courses_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PutCoursesByIdRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/CourseForPostCoursesResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/courses/{id} [put]
func (r *CourseRouter) UpdateCourse(c *echo.Context) error {
	courseID := c.Param("id")
	if courseID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador del curso.")
	}

	userID, role := requesterFromContext(c)
	var req UpdateCourseRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	var tierPtr *entities.AccessTier
	if req.AccessTier != nil {
		t := entities.AccessTier(*req.AccessTier)
		tierPtr = &t
	}

	var statusPtr *entities.ContentStatus
	if req.Status != nil && *req.Status != "" {
		st := entities.ContentStatus(*req.Status)
		statusPtr = &st
	}

	updated, err := r.updateCourseHandler.Handle(c.Request().Context(), courseCmd.UpdateCourseCommand{
		CourseID:      courseID,
		Title:         req.Title,
		Description:   req.Description,
		Level:         req.Level,
		CategoryID:    req.CategoryID.Value,
		CategoryIDSet: req.CategoryID.Set,
		CoverImageURL: req.CoverImageURL,
		AccessTier:    tierPtr,
		PriceCents:    req.PriceCents,
		Status:        statusPtr,
		SortOrder:     req.SortOrder,
		ChangeSummary: req.ChangeSummary,
		RequesterID:   userID,
		RequesterRole: role,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo actualizar el curso.", err)
	}

	return c.JSON(http.StatusOK, updated)
}

// DeleteCourse handles DELETE /api/v1/courses/:id.
// @Tags Cursos y revisión
// @Summary Eliminar courses/{id}
// @Description Acceso: sesión Bearer requerida. Docente, administrador o moderador. Implementación: `internal/interface/api/rest/routes/course/mutations.go:DeleteCourse`.
// @ID delete_api_v1_courses_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"course_id":{"type":"string"},"status":{"type":"string"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/courses/{id} [delete]
func (r *CourseRouter) DeleteCourse(c *echo.Context) error {
	courseID := c.Param("id")
	if courseID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador del curso.")
	}

	userID, role := requesterFromContext(c)
	if err := r.deleteCourseHandler.Handle(c.Request().Context(), courseCmd.DeleteCourseCommand{
		CourseID:      courseID,
		RequesterID:   userID,
		RequesterRole: role,
	}); err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo eliminar el curso.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"status":    "deleted",
		"course_id": courseID,
	})
}
