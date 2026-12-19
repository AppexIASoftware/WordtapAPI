package lesson

import (
	"net/http"

	gamecommands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/gamification/commands"
	lessoncommands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/lesson/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
	"github.com/labstack/echo/v5"
)

// @Schema TeacherGameForPostLessonsByIdGamesCreateResponse {"nullable":true,"properties":{"access_tier":{"type":"string"},"allowed_mistakes":{"type":"integer"},"assigned_classroom_ids":{"nullable":true,"type":"string"},"assigned_course_ids":{"nullable":true,"type":"string"},"audience_scope":{"type":"string"},"base_archetype":{"type":"string"},"category":{"$ref":"#/components/schemas/ContentCategoryForPostVaultCategoriesResponse"},"category_id":{"nullable":true,"type":"string"},"completed":{"type":"boolean"},"completed_stars":{"type":"integer"},"completions_count":{"type":"integer"},"course":{"$ref":"#/components/schemas/CourseForGetAdminCourseReviewsResponseCourse"},"course_id":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"custom_words_json":{"nullable":true,"type":"string"},"description":{"nullable":true,"type":"string"},"has_progress":{"type":"boolean"},"id":{"type":"string"},"is_active":{"type":"boolean"},"is_global":{"type":"boolean"},"is_published_standalone":{"type":"boolean"},"item_count":{"type":"integer"},"level":{"type":"string"},"owner_type":{"type":"string"},"reward_xp":{"type":"integer"},"sort_order":{"type":"integer"},"source_id":{"nullable":true,"type":"string"},"source_type":{"type":"string"},"teacher":{"$ref":"#/components/schemas/AdminCourseAuthor"},"teacher_id":{"type":"string"},"time_limit_seconds":{"type":"integer"},"title":{"type":"string"},"updated_at":{"format":"date-time","type":"string"},"usage_count":{"type":"integer"}},"title":"TeacherGameForPostLessonsByIdGamesCreateResponse","type":"object"}
// @Schema PostLessonsByIdGamesCreateRequest {"type":"object","properties":{"course_id":{"type":"string","nullable":true},"category_id":{"type":"string","nullable":true},"base_archetype":{"type":"string"},"title":{"type":"string"},"description":{"type":"string","nullable":true},"level":{"type":"string"},"access_tier":{"type":"string"},"time_limit_seconds":{"type":"integer"},"allowed_mistakes":{"type":"integer"},"reward_xp":{"type":"integer"},"item_count":{"type":"integer"},"source_type":{"type":"string"},"source_id":{"type":"string","nullable":true},"custom_words_json":{"type":"string","nullable":true},"is_published_standalone":{"type":"boolean"},"audience_scope":{"type":"string"},"assigned_course_ids":{"type":"array","items":{"type":"string"}},"assigned_classroom_ids":{"type":"array","items":{"type":"string"}}}}
// @Schema CourseForGetAdminCourseReviewsResponseCourse {"nullable":true,"properties":{"access_tier":{"type":"string"},"author":{"$ref":"#/components/schemas/TeacherVaultAuthor"},"category":{"nullable":true,"properties":{"created_at":{},"description":{},"id":{},"is_active":{},"name":{},"slug":{}},"title":"ContentCategory","type":"object"},"category_id":{"nullable":true,"type":"string"},"cover_image_url":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"created_by":{"nullable":true,"type":"string"},"currency":{"type":"string"},"description":{"nullable":true,"type":"string"},"has_pending_draft":{"type":"boolean"},"id":{"type":"string"},"lessons":{"items":{},"nullable":true,"type":"array"},"level":{"type":"string"},"origin_course_id":{"nullable":true,"type":"string"},"owner_type":{"type":"string"},"price_cents":{"type":"integer"},"slug":{"type":"string"},"sort_order":{"type":"integer"},"source_lang":{"type":"string"},"status":{"type":"string"},"target_lang":{"type":"string"},"title":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"CourseForGetAdminCourseReviewsResponseCourse","type":"object"}
// @Schema AdminCourseAuthor {"nullable":true,"properties":{"access_tier":{"type":"string"},"avatar_url":{"nullable":true,"type":"string"},"bio":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"email":{"type":"string"},"email_verified_at":{"format":"date-time","nullable":true,"type":"string"},"id":{"type":"string"},"is_active":{"type":"boolean"},"learning_level":{"type":"string"},"learning_stats":{"nullable":true,"properties":{"accuracy_percent":{},"current_streak_days":{},"games_completed":{},"last_activity_date":{},"last_life_lost_at":{},"lessons_completed":{},"lives_remaining":{},"longest_streak_days":{},"max_lives":{},"total_points":{},"total_stars":{},"updated_at":{},"user":{},"user_id":{},"words_learned":{}},"title":"UserLearningStats","type":"object"},"name":{"type":"string"},"notification_preference":{"nullable":true,"properties":{"daily_word_enabled":{},"enabled":{},"reminder_enabled":{},"reminder_time":{},"timezone":{},"updated_at":{},"user":{},"user_id":{}},"title":"NotificationPreference","type":"object"},"preferred_language":{"type":"string"},"role":{"type":"string"},"specialty":{"nullable":true,"type":"string"},"timezone":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"AdminCourseAuthor","type":"object"}
// @Tags Lecciones
// @Summary Crear lessons/{id}/games/create
// @Description Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/lesson/create_game.go:Create`.
// @ID post_api_v1_lessons_id_games_create
// @Security BearerAuth
// @Params [{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostLessonsByIdGamesCreateRequest"}}}}
// @Responses {"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/TeacherGameForPostLessonsByIdGamesCreateResponse"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"409":{"description":"Conflicto con el estado actual.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"422":{"description":"Datos no procesables."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/lessons/{id}/games/create [post]
func (r *LessonGameRouter) Create(c *echo.Context) error {
	var game gamecommands.CreateTeacherGameCommand
	if err := c.Bind(&game); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}
	userID, _ := c.Get("user_id").(string)
	role, _ := c.Get("user_role").(string)
	created, err := r.createHandler.Handle(c.Request().Context(), lessoncommands.CreateLessonGameCommand{
		LessonID: c.Param("id"), RequesterID: userID, RequesterRole: entities.UserRole(role), Game: game,
	})
	if err != nil {
		return writeLessonGameError(c, err, "No se pudo crear la actividad.")
	}
	return c.JSON(http.StatusCreated, map[string]any{"success": true, "data": created})
}
