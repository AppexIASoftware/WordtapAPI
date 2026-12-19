package vocabulary

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	vocabCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/vocabulary/commands"
	vocabQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/vocabulary/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type SM2Router struct {
	listDueHandler  *vocabQuery.ListDueReviewsHandler
	recordHandler   *vocabCmd.RecordSM2ReviewHandler
	insightsHandler *vocabQuery.GetReviewInsightsHandler
}

func NewSM2Router(
	listDueHandler *vocabQuery.ListDueReviewsHandler,
	recordHandler *vocabCmd.RecordSM2ReviewHandler,
) *SM2Router {
	return &SM2Router{
		listDueHandler: listDueHandler,
		recordHandler:  recordHandler,
	}
}

// WithInsightsHandler enables GET /api/v1/vocabulary/review-insights on SM2Router.
func (r *SM2Router) WithInsightsHandler(handler *vocabQuery.GetReviewInsightsHandler) *SM2Router {
	r.insightsHandler = handler
	return r
}

func (r *SM2Router) RegisterRoutes(v1 *echo.Group, authRequired echo.MiddlewareFunc) {
	group := v1.Group("/vocabulary")
	group.Use(authRequired)
	group.GET("/review-due", r.ListDue)
	group.GET("/review-insights", r.GetInsights)
	group.POST("/review-answer", r.RecordAnswer)
}

// @Schema UserVocabularyForGetVocabularyReviewDueResponse {"properties":{"content_bank_item":{"$ref":"#/components/schemas/ContentBankItemForGetVocabularyReviewDueResponseContentBankItem"},"content_bank_item_id":{"nullable":true,"type":"string"},"ease_factor":{"type":"number"},"id":{"type":"string"},"interval_days":{"type":"integer"},"is_difficult":{"type":"boolean"},"is_favorite":{"type":"boolean"},"last_reviewed_at":{"format":"date-time","nullable":true,"type":"string"},"next_review_date":{"format":"date-time","nullable":true,"type":"string"},"repetition_number":{"type":"integer"},"times_correct":{"type":"integer"},"times_seen":{"type":"integer"},"user":{"$ref":"#/components/schemas/TeacherVaultAuthor"},"user_id":{"type":"string"}},"title":"UserVocabularyForGetVocabularyReviewDueResponse","type":"object"}
// @Schema ContentBankItemForGetVocabularyReviewDueResponseContentBankItem {"nullable":true,"properties":{"author":{},"bank_type":{},"bank_type_ref":{},"category":{},"category_id":{},"cefr_level":{},"created_at":{},"created_by":{},"difficulty":{},"explanation":{},"id":{},"ipa":{},"metadata":{},"prompt_text":{},"source_lang":{},"status":{},"target_lang":{},"target_text":{},"updated_at":{}},"title":"ContentBankItemForGetVocabularyReviewDueResponseContentBankItem","type":"object"}
// @Schema TeacherVaultAuthor {"nullable":true,"properties":{"access_tier":{},"avatar_url":{},"bio":{},"created_at":{},"email":{},"email_verified_at":{},"id":{},"is_active":{},"learning_level":{},"learning_stats":{},"name":{},"notification_preference":{},"preferred_language":{},"role":{},"specialty":{},"timezone":{},"updated_at":{}},"title":"TeacherVaultAuthor","type":"object"}
// @Tags Vocabulario y repaso
// @Summary Listar vocabulary/review-due
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/vocabulary/sm2_router.go:ListDue`.
// @ID get_api_v1_vocabulary_review_due
// @Security BearerAuth
// @Params [{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"items","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"count":{"type":"integer"},"items":{"items":{"$ref":"#/components/schemas/UserVocabularyForGetVocabularyReviewDueResponse"},"nullable":true,"type":"array"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/vocabulary/review-due [get]
func (r *SM2Router) ListDue(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	limit, _ := strconv.Atoi(c.QueryParam("limit"))

	var itemIDs []string
	if rawItems := strings.TrimSpace(c.QueryParam("items")); rawItems != "" {
		for _, part := range strings.Split(rawItems, ",") {
			if id := strings.TrimSpace(part); id != "" {
				itemIDs = append(itemIDs, id)
				if len(itemIDs) >= 50 {
					break
				}
			}
		}
	}

	items, err := r.listDueHandler.Handle(c.Request().Context(), vocabQuery.ListDueReviewsQuery{
		UserID:  userID,
		Limit:   limit,
		ItemIDs: itemIDs,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudieron cargar los repasos pendientes.", err)
	}
	return c.JSON(http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

// GetInsights handles GET /api/v1/vocabulary/review-insights for the authenticated learner.
// @Schema VocabularyReviewInsightsResponse {"properties":{"count":{"type":"integer"},"items":{"items":{"$ref":"#/components/schemas/ReviewInsightItem"},"nullable":true,"type":"array"},"summary":{"properties":{"accuracy_pct":{"type":"integer"},"difficult_count":{"type":"integer"},"due_count":{"type":"integer"},"mastered_count":{"type":"integer"},"pending_count":{"type":"integer"},"total_tracked":{"type":"integer"}},"title":"ReviewInsightsSummary","type":"object"}},"type":"object"}
// @Schema ReviewInsightItem {"properties":{"accuracy_pct":{"type":"integer"},"course_id":{"type":"string"},"course_title":{"type":"string"},"ease_factor":{"type":"number"},"explanation":{"type":"string"},"fail_count":{"type":"integer"},"interval_days":{"type":"integer"},"ipa":{"type":"string"},"is_difficult":{"type":"boolean"},"item_id":{"type":"string"},"item_kind":{"type":"string"},"lesson_id":{"type":"string"},"lesson_title":{"type":"string"},"mastery_state":{"type":"string"},"next_review_date":{"format":"date-time","nullable":true,"type":"string"},"repetition_number":{"type":"integer"},"term":{"type":"string"},"times_correct":{"type":"integer"},"times_seen":{"type":"integer"},"translation":{"type":"string"}},"title":"ReviewInsightItem","type":"object"}
// @Tags Vocabulario y repaso
// @Summary Consultar vocabulary/review-insights
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/vocabulary/sm2_router.go:GetInsights`.
// @ID get_api_v1_vocabulary_review_insights
// @Security BearerAuth
// @Params [{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"filter","in":"query","schema":{"type":"string"}},{"name":"course_id","in":"query","schema":{"type":"string"}},{"name":"classroom_id","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/VocabularyReviewInsightsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."},"501":{"description":"Not Implemented","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/vocabulary/review-insights [get]
func (r *SM2Router) GetInsights(c *echo.Context) error {
	if r.insightsHandler == nil {
		return response.Fail(c, http.StatusNotImplemented, "Resumen de repaso no habilitado.")
	}
	userID, _ := c.Get("user_id").(string)
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	res, err := r.insightsHandler.Handle(c.Request().Context(), vocabQuery.GetReviewInsightsQuery{
		UserID:      userID,
		Filter:      c.QueryParam("filter"),
		CourseID:    c.QueryParam("course_id"),
		ClassroomID: c.QueryParam("classroom_id"),
		Limit:       limit,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo cargar el detalle de repaso.", err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"summary": res.Summary,
		"items":   res.Items,
		"count":   len(res.Items),
	})
}

type recordSM2AnswerRequest struct {
	ItemID   string `json:"item_id"`
	ItemKind string `json:"item_kind"`
	Quality  int    `json:"quality"`
}

// @Schema UserVocabularyForPostVocabularyReviewAnswerResponse {"nullable":true,"properties":{"content_bank_item":{"$ref":"#/components/schemas/ContentBankItemForPostLessonsByIdItemsResponseContentBankItem"},"content_bank_item_id":{"nullable":true,"type":"string"},"ease_factor":{"type":"number"},"id":{"type":"string"},"interval_days":{"type":"integer"},"is_difficult":{"type":"boolean"},"is_favorite":{"type":"boolean"},"last_reviewed_at":{"format":"date-time","nullable":true,"type":"string"},"next_review_date":{"format":"date-time","nullable":true,"type":"string"},"repetition_number":{"type":"integer"},"times_correct":{"type":"integer"},"times_seen":{"type":"integer"},"user":{"$ref":"#/components/schemas/CurrentAccountUser"},"user_id":{"type":"string"}},"title":"UserVocabularyForPostVocabularyReviewAnswerResponse","type":"object"}
// @Schema ContentBankItemForPostLessonsByIdItemsResponseContentBankItem {"nullable":true,"properties":{"author":{"$ref":"#/components/schemas/AdminCourseAuthor"},"bank_type":{"type":"string"},"bank_type_ref":{"$ref":"#/components/schemas/ContentBankTypeForPostTeacherVaultItemsResponseBankTypeRef"},"category":{"$ref":"#/components/schemas/ContentCategoryForPostVaultCategoriesResponse"},"category_id":{"nullable":true,"type":"string"},"cefr_level":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"created_by":{"nullable":true,"type":"string"},"difficulty":{"type":"integer"},"explanation":{"nullable":true,"type":"string"},"id":{"type":"string"},"ipa":{"nullable":true,"type":"string"},"metadata":{"type":"string"},"prompt_text":{"type":"string"},"source_lang":{"type":"string"},"status":{"type":"string"},"target_lang":{"type":"string"},"target_text":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"ContentBankItemForPostLessonsByIdItemsResponseContentBankItem","type":"object"}
// @Schema CurrentAccountUser {"nullable":true,"properties":{"access_tier":{"type":"string"},"avatar_url":{"nullable":true,"type":"string"},"bio":{"nullable":true,"type":"string"},"created_at":{"format":"date-time","type":"string"},"email":{"type":"string"},"email_verified_at":{"format":"date-time","nullable":true,"type":"string"},"id":{"type":"string"},"is_active":{"type":"boolean"},"learning_level":{"type":"string"},"learning_stats":{"$ref":"#/components/schemas/UserLearningStatsForPostAdminContentReportsByIdDecisionResponseReporterUserLearningStats"},"name":{"type":"string"},"notification_preference":{"$ref":"#/components/schemas/NotificationPreference"},"preferred_language":{"type":"string"},"role":{"type":"string"},"specialty":{"nullable":true,"type":"string"},"timezone":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"CurrentAccountUser","type":"object"}
// @Schema UserLearningStatsForPostAdminContentReportsByIdDecisionResponseReporterUserLearningStats {"nullable":true,"properties":{"accuracy_percent":{"type":"number"},"current_streak_days":{"type":"integer"},"games_completed":{"type":"integer"},"last_activity_date":{"format":"date-time","nullable":true,"type":"string"},"last_life_lost_at":{"format":"date-time","nullable":true,"type":"string"},"lessons_completed":{"type":"integer"},"lives_remaining":{"type":"integer"},"longest_streak_days":{"type":"integer"},"max_lives":{"type":"integer"},"total_points":{"type":"integer"},"total_stars":{"type":"integer"},"updated_at":{"format":"date-time","type":"string"},"user":{"$ref":"#/components/schemas/TeacherVaultAuthor"},"user_id":{"type":"string"},"words_learned":{"type":"integer"}},"title":"UserLearningStats","type":"object"}
// @Schema NotificationPreference {"nullable":true,"properties":{"daily_word_enabled":{"type":"boolean"},"enabled":{"type":"boolean"},"reminder_enabled":{"type":"boolean"},"reminder_time":{"type":"string"},"timezone":{"type":"string"},"updated_at":{"format":"date-time","type":"string"},"user":{"$ref":"#/components/schemas/TeacherVaultAuthor"},"user_id":{"type":"string"}},"title":"NotificationPreference","type":"object"}
// @Tags Vocabulario y repaso
// @Summary Registrar vocabulary/review-answer
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/vocabulary/sm2_router.go:RecordAnswer`.
// @ID post_api_v1_vocabulary_review_answer
// @Security BearerAuth
// @RequestDTO recordSM2AnswerRequest required
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/UserVocabularyForPostVocabularyReviewAnswerResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/vocabulary/review-answer [post]
func (r *SM2Router) RecordAnswer(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	var req recordSM2AnswerRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Formato de solicitud inválido.", err)
	}

	updated, err := r.recordHandler.Handle(c.Request().Context(), vocabCmd.RecordSM2ReviewCommand{
		UserID:   userID,
		ItemID:   req.ItemID,
		ItemKind: req.ItemKind,
		Quality:  req.Quality,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, err.Error(), err)
	}
	return c.JSON(http.StatusOK, updated)
}
