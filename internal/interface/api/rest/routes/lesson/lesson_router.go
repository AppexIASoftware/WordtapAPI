package lesson

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/lesson/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/lesson/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type LessonRouter struct {
	getLessonDetailHandler   *queries.GetLessonDetailHandler
	listCourseLessonsHandler *queries.ListCourseLessonsHandler
	createLessonHandler      *commands.CreateLessonHandler
	updateLessonHandler      *commands.UpdateLessonHandler
	deleteLessonHandler      *commands.DeleteLessonHandler
	saveLessonItemHandler    *commands.SaveLessonItemHandler
	deleteLessonItemHandler  *commands.DeleteLessonItemHandler
}

func (r *LessonRouter) WithContentPolicy(policy *access.ContentPolicy) *LessonRouter {
	r.getLessonDetailHandler.WithContentPolicy(policy)
	return r
}

func NewLessonRouter(
	lessonRepo repositories.LessonRepository,
	listCourseLessonsHandler *queries.ListCourseLessonsHandler,
	createLessonHandler *commands.CreateLessonHandler,
	updateLessonHandler *commands.UpdateLessonHandler,
	deleteLessonHandler *commands.DeleteLessonHandler,
	saveLessonItemHandler *commands.SaveLessonItemHandler,
	deleteLessonItemHandler *commands.DeleteLessonItemHandler,
) *LessonRouter {
	return &LessonRouter{
		getLessonDetailHandler:   queries.NewGetLessonDetailHandler(lessonRepo),
		listCourseLessonsHandler: listCourseLessonsHandler,
		createLessonHandler:      createLessonHandler,
		updateLessonHandler:      updateLessonHandler,
		deleteLessonHandler:      deleteLessonHandler,
		saveLessonItemHandler:    saveLessonItemHandler,
		deleteLessonItemHandler:  deleteLessonItemHandler,
	}
}

func (r *LessonRouter) RegisterRoutes(
	v1 *echo.Group,
	authRequired echo.MiddlewareFunc,
	studentOrStaff echo.MiddlewareFunc,
	instructorOrAdmin echo.MiddlewareFunc,
) {
	// Course lessons (students and staff: instructor, admin, moderator)
	v1.GET("/courses/:course_id/lessons", r.ListCourseLessons, authRequired, studentOrStaff)
	v1.POST("/courses/:course_id/lessons", r.CreateLesson, authRequired, instructorOrAdmin)

	// Single lesson management
	lessonsGroup := v1.Group("/lessons")
	lessonsGroup.GET("/:id", r.GetLessonDetail, authRequired, studentOrStaff)
	lessonsGroup.PUT("/:id", r.UpdateLesson, authRequired, instructorOrAdmin)
	lessonsGroup.DELETE("/:id", r.DeleteLesson, authRequired, instructorOrAdmin)
	lessonsGroup.POST("/:id/items", r.SaveLessonItem, authRequired, instructorOrAdmin)
	lessonsGroup.DELETE("/:id/items/:item_id", r.DeleteLessonItem, authRequired, instructorOrAdmin)
}

// GetLessonDetail handles GET /api/v1/lessons/:id
// @Schema LessonDetailDTO {"nullable":true,"properties":{"accessTier":{"type":"string"},"categoryName":{"type":"string"},"id":{"type":"string"},"intro":{"type":"string"},"items":{"items":{"$ref":"#/components/schemas/LessonItemDTO"},"nullable":true,"type":"array"},"sectionTitle":{"type":"string"},"subtitle":{"type":"string"},"title":{"type":"string"}},"title":"LessonDetailDTO","type":"object"}
// @Schema LessonItemDTO {"properties":{"badgeType":{"type":"string"},"badgeValue":{"type":"string"},"exampleOrPronounce":{"type":"string"},"id":{"type":"string"},"note":{"type":"string"},"noteType":{"type":"string"},"title":{"type":"string"},"translation":{"type":"string"}},"title":"LessonItemDTO","type":"object"}
// @Tags Lecciones
// @Summary Consultar lessons/{id}
// @Description Acceso: sesión Bearer requerida. Estudiante, docente, administrador o moderador. Implementación: `internal/interface/api/rest/routes/lesson/lesson_router.go:GetLessonDetail`.
// @ID get_api_v1_lessons_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/LessonDetailDTO"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/lessons/{id} [get]
func (r *LessonRouter) GetLessonDetail(c *echo.Context) error {
	identifier := c.Param("id")
	if identifier == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la lección.")
	}

	ctx := c.Request().Context()
	userID, _ := c.Get("user_id").(string)
	role, _ := c.Get("user_role").(string)
	dto, err := r.getLessonDetailHandler.Handle(ctx, queries.GetLessonDetailQuery{Identifier: identifier, RequesterID: userID, RequesterRole: entities.UserRole(role)})
	if err != nil {
		if errors.Is(err, access.ErrContentDenied) {
			return response.Fail(c, http.StatusNotFound, "No se encontró la lección.")
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.Fail(c, http.StatusNotFound, "No se encontró la lección.")
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo cargar la lección.", err)
	}

	return c.JSON(http.StatusOK, dto)
}

// ListCourseLessons handles GET /api/v1/courses/:course_id/lessons
// @Schema LessonForGetCoursesByCourseIdLessonsResponse {"properties":{"access_tier":{"type":"string"},"category":{"$ref":"#/components/schemas/ContentCategoryForPostVaultCategoriesResponse"},"category_id":{"nullable":true,"type":"string"},"course":{"$ref":"#/components/schemas/CourseForGetAdminCourseReviewsResponseCourse"},"course_id":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"description":{"nullable":true,"type":"string"},"estimated_minutes":{"nullable":true,"type":"integer"},"id":{"type":"string"},"items":{"items":{"properties":{"content_bank_item":{},"content_bank_item_id":{},"content_text":{},"id":{},"is_required":{},"item_type":{},"lesson":{},"lesson_id":{},"origin_item_id":{},"sort_order":{}},"title":"LessonItem","type":"object"},"nullable":true,"type":"array"},"origin_lesson_id":{"nullable":true,"type":"string"},"slug":{"type":"string"},"sort_order":{"type":"integer"},"status":{"type":"string"},"title":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"LessonForGetCoursesByCourseIdLessonsResponse","type":"object"}
// @Tags Lecciones
// @Summary Listar courses/{course_id}/lessons
// @Description Acceso: sesión Bearer requerida. Estudiante, docente, administrador o moderador. Implementación: `internal/interface/api/rest/routes/lesson/lesson_router.go:ListCourseLessons`.
// @ID get_api_v1_courses_course_id_lessons
// @Security BearerAuth
// @Params [{"name":"course_id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"items":{"$ref":"#/components/schemas/LessonForGetCoursesByCourseIdLessonsResponse"},"nullable":true,"type":"array"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/courses/{course_id}/lessons [get]
func (r *LessonRouter) ListCourseLessons(c *echo.Context) error {
	courseID := c.Param("course_id")
	if courseID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador del curso.")
	}

	userID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)

	ctx := c.Request().Context()
	lessons, err := r.listCourseLessonsHandler.Handle(ctx, queries.ListCourseLessonsQuery{
		CourseID:      courseID,
		RequesterID:   userID,
		RequesterRole: entities.UserRole(roleStr),
	})
	if err != nil {
		if errors.Is(err, queries.ErrCourseLessonsAccessDenied) {
			if userID == "" {
				return response.Fail(c, http.StatusNotFound, "No se encontró el curso.")
			}
			return response.Fail(c, http.StatusForbidden, "No tienes permisos para ver las lecciones de este curso.")
		}
		if errors.Is(err, queries.ErrCourseLessonsNotFound) {
			return response.Fail(c, http.StatusNotFound, "No se encontró el curso.")
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar las lecciones.", err)
	}

	return c.JSON(http.StatusOK, lessons)
}

type CreateLessonRequest struct {
	Title            string  `json:"title"`
	Description      *string `json:"description"`
	EstimatedMinutes *int    `json:"estimated_minutes"`
	SortOrder        int     `json:"sort_order"`
}

// CreateLesson handles POST /api/v1/courses/:course_id/lessons
// @Schema LessonForPutLessonsByIdResponse {"nullable":true,"properties":{"access_tier":{"type":"string"},"category":{"$ref":"#/components/schemas/ContentCategoryForPostVaultCategoriesResponse"},"category_id":{"nullable":true,"type":"string"},"course":{"$ref":"#/components/schemas/CourseForPostCoursesByCourseIdLessonsResponseCourse"},"course_id":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"description":{"nullable":true,"type":"string"},"estimated_minutes":{"nullable":true,"type":"integer"},"id":{"type":"string"},"items":{"items":{"$ref":"#/components/schemas/LessonItemForPostCoursesByCourseIdLessonsResponseItems"},"nullable":true,"type":"array"},"origin_lesson_id":{"nullable":true,"type":"string"},"slug":{"type":"string"},"sort_order":{"type":"integer"},"status":{"type":"string"},"title":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"LessonForPutLessonsByIdResponse","type":"object"}
// @Schema LessonItemForPostCoursesByCourseIdLessonsResponseItems {"properties":{"content_bank_item":{"$ref":"#/components/schemas/ContentBankItemForGetVocabularyReviewDueResponseContentBankItem"},"content_bank_item_id":{"nullable":true,"type":"string"},"content_text":{"nullable":true,"type":"string"},"id":{"type":"string"},"is_required":{"type":"boolean"},"item_type":{"type":"string"},"lesson":{"$ref":"#/components/schemas/LessonForGetAdminContentReportsResponseLesson"},"lesson_id":{"type":"string"},"origin_item_id":{"nullable":true,"type":"string"},"sort_order":{"type":"integer"}},"title":"LessonItemForPostCoursesByCourseIdLessonsResponseItems","type":"object"}
// @Tags Lecciones
// @Summary Crear courses/{course_id}/lessons
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/lesson/lesson_router.go:CreateLesson`.
// @ID post_api_v1_courses_course_id_lessons
// @Security BearerAuth
// @Params [{"name":"course_id","in":"path","required":true,"schema":{"type":"string"}}]
// @RequestDTO CreateLessonRequest required
// @Responses {"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/LessonForPutLessonsByIdResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/courses/{course_id}/lessons [post]
func (r *LessonRouter) CreateLesson(c *echo.Context) error {
	courseID := c.Param("course_id")
	if courseID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador del curso.")
	}

	var req CreateLessonRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	userIDVal := c.Get("user_id")
	userID, _ := userIDVal.(string)

	roleVal := c.Get("user_role")
	roleStr, _ := roleVal.(string)

	ctx := c.Request().Context()
	lesson, err := r.createLessonHandler.Handle(ctx, commands.CreateLessonCommand{
		CourseID:         courseID,
		Title:            req.Title,
		Description:      req.Description,
		EstimatedMinutes: req.EstimatedMinutes,
		SortOrder:        req.SortOrder,
		RequesterID:      userID,
		RequesterRole:    entities.UserRole(roleStr),
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo crear la lección.", err)
	}

	return c.JSON(http.StatusCreated, lesson)
}

type UpdateLessonRequest struct {
	Title            *string `json:"title"`
	Description      *string `json:"description"`
	EstimatedMinutes *int    `json:"estimated_minutes"`
	SortOrder        *int    `json:"sort_order"`
}

// UpdateLesson handles PUT /api/v1/lessons/:id
// @Tags Lecciones
// @Summary Actualizar lessons/{id}
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/lesson/lesson_router.go:UpdateLesson`.
// @ID put_api_v1_lessons_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @RequestDTO UpdateLessonRequest required
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/LessonForPutLessonsByIdResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/lessons/{id} [put]
func (r *LessonRouter) UpdateLesson(c *echo.Context) error {
	lessonID := c.Param("id")
	if lessonID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la lección.")
	}

	var req UpdateLessonRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	userIDVal := c.Get("user_id")
	userID, _ := userIDVal.(string)

	roleVal := c.Get("user_role")
	roleStr, _ := roleVal.(string)

	ctx := c.Request().Context()
	lesson, err := r.updateLessonHandler.Handle(ctx, commands.UpdateLessonCommand{
		LessonID:         lessonID,
		Title:            req.Title,
		Description:      req.Description,
		EstimatedMinutes: req.EstimatedMinutes,
		SortOrder:        req.SortOrder,
		RequesterID:      userID,
		RequesterRole:    entities.UserRole(roleStr),
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo actualizar la lección.", err)
	}

	return c.JSON(http.StatusOK, lesson)
}

// DeleteLesson handles DELETE /api/v1/lessons/:id
// @Tags Lecciones
// @Summary Eliminar lessons/{id}
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/lesson/lesson_router.go:DeleteLesson`.
// @ID delete_api_v1_lessons_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"lesson_id":{"type":"string"},"status":{"type":"string"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/lessons/{id} [delete]
func (r *LessonRouter) DeleteLesson(c *echo.Context) error {
	lessonID := c.Param("id")
	if lessonID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la lección.")
	}

	userIDVal := c.Get("user_id")
	userID, _ := userIDVal.(string)

	roleVal := c.Get("user_role")
	roleStr, _ := roleVal.(string)

	ctx := c.Request().Context()
	err := r.deleteLessonHandler.Handle(ctx, commands.DeleteLessonCommand{
		LessonID:      lessonID,
		RequesterID:   userID,
		RequesterRole: entities.UserRole(roleStr),
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo eliminar la lección.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{"status": "deleted", "lesson_id": lessonID})
}

type SaveLessonItemRequest struct {
	ID                string  `json:"id"`
	ContentBankItemID *string `json:"content_bank_item_id"`
	ItemType          string  `json:"item_type"`
	ContentText       *string `json:"content_text"`
	SortOrder         int     `json:"sort_order"`
	IsRequired        bool    `json:"is_required"`
}

// SaveLessonItem handles POST /api/v1/lessons/:id/items
// @Schema LessonItemForPostLessonsByIdItemsResponse {"nullable":true,"properties":{"content_bank_item":{"$ref":"#/components/schemas/ContentBankItemForPostLessonsByIdItemsResponseContentBankItem"},"content_bank_item_id":{"nullable":true,"type":"string"},"content_text":{"nullable":true,"type":"string"},"id":{"type":"string"},"is_required":{"type":"boolean"},"item_type":{"type":"string"},"lesson":{"$ref":"#/components/schemas/LessonForPostLessonsByIdItemsResponseLesson"},"lesson_id":{"type":"string"},"origin_item_id":{"nullable":true,"type":"string"},"sort_order":{"type":"integer"}},"title":"LessonItemForPostLessonsByIdItemsResponse","type":"object"}
// @Schema PostLessonsByIdItemsRequest {"type":"object","properties":{"id":{"type":"string"},"content_bank_item_id":{"type":"string","nullable":true},"item_type":{"type":"string"},"content_text":{"type":"string","nullable":true},"sort_order":{"type":"integer"},"is_required":{"type":"boolean"}}}
// @Tags Lecciones
// @Summary Guardar lessons/{id}/items
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/lesson/lesson_router.go:SaveLessonItem`.
// @ID post_api_v1_lessons_id_items
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostLessonsByIdItemsRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/LessonItemForPostLessonsByIdItemsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/lessons/{id}/items [post]
func (r *LessonRouter) SaveLessonItem(c *echo.Context) error {
	lessonID := c.Param("id")
	if lessonID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la lección.")
	}

	var req SaveLessonItemRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	userIDVal := c.Get("user_id")
	userID, _ := userIDVal.(string)

	roleVal := c.Get("user_role")
	roleStr, _ := roleVal.(string)

	ctx := c.Request().Context()
	item, err := r.saveLessonItemHandler.Handle(ctx, commands.SaveLessonItemCommand{
		ItemID:            req.ID,
		LessonID:          lessonID,
		ContentBankItemID: req.ContentBankItemID,
		ItemType:          entities.LessonContentType(req.ItemType),
		ContentText:       req.ContentText,
		SortOrder:         req.SortOrder,
		IsRequired:        req.IsRequired,
		RequesterID:       userID,
		RequesterRole:     entities.UserRole(roleStr),
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo guardar la tarjeta de la lección.", err)
	}

	return c.JSON(http.StatusOK, item)
}

// DeleteLessonItem handles DELETE /api/v1/lessons/:id/items/:item_id
// @Tags Lecciones
// @Summary Eliminar lessons/{id}/items/{item_id}
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/lesson/lesson_router.go:DeleteLessonItem`.
// @ID delete_api_v1_lessons_id_items_item_id
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}},{"name":"item_id","in":"path","required":true,"schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"item_id":{"type":"string"},"status":{"type":"string"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/lessons/{id}/items/{item_id} [delete]
func (r *LessonRouter) DeleteLessonItem(c *echo.Context) error {
	lessonID := c.Param("id")
	itemID := c.Param("item_id")
	if lessonID == "" || itemID == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la lección o de la tarjeta.")
	}

	userIDVal := c.Get("user_id")
	userID, _ := userIDVal.(string)

	roleVal := c.Get("user_role")
	roleStr, _ := roleVal.(string)

	ctx := c.Request().Context()
	err := r.deleteLessonItemHandler.Handle(ctx, commands.DeleteLessonItemCommand{
		LessonID:      lessonID,
		ItemID:        itemID,
		RequesterID:   userID,
		RequesterRole: entities.UserRole(roleStr),
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo eliminar la tarjeta de la lección.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{"status": "deleted", "item_id": itemID})
}
