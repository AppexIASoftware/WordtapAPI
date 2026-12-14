package gamification

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/gamification/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/gamification/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type GameRouter struct {
	reorderHandler          *commands.ReorderTeacherGamesHandler
	createHandler           *commands.CreateTeacherGameHandler
	updateHandler           *commands.UpdateTeacherGameHandler
	deleteHandler           *commands.DeleteTeacherGameHandler
	listHandler             *queries.ListTeacherGamesHandler
	getHandler              *queries.GetTeacherGameDetailHandler
	listAdminGamesHandler   *queries.ListAdminGamesHandler
	listGlobalGamesHandler  *queries.ListGlobalGamesHandler
	createGlobalGameHandler *commands.CreateGlobalGameHandler
	updateGlobalGameHandler *commands.UpdateGlobalGameHandler
	deleteGlobalGameHandler *commands.DeleteGlobalGameHandler
	rbacEvaluator           *access.RBACPolicyEvaluator
}

func NewGameRouter(
	createHandler *commands.CreateTeacherGameHandler,
	updateHandler *commands.UpdateTeacherGameHandler,
	deleteHandler *commands.DeleteTeacherGameHandler,
	listHandler *queries.ListTeacherGamesHandler,
	getHandler *queries.GetTeacherGameDetailHandler,
	listAdminGamesHandler *queries.ListAdminGamesHandler,
	listGlobalGamesHandler *queries.ListGlobalGamesHandler,
	createGlobalGameHandler *commands.CreateGlobalGameHandler,
	updateGlobalGameHandler *commands.UpdateGlobalGameHandler,
	deleteGlobalGameHandler *commands.DeleteGlobalGameHandler,
) *GameRouter {
	return &GameRouter{
		createHandler:           createHandler,
		updateHandler:           updateHandler,
		deleteHandler:           deleteHandler,
		listHandler:             listHandler,
		getHandler:              getHandler,
		listAdminGamesHandler:   listAdminGamesHandler,
		listGlobalGamesHandler:  listGlobalGamesHandler,
		createGlobalGameHandler: createGlobalGameHandler,
		updateGlobalGameHandler: updateGlobalGameHandler,
		deleteGlobalGameHandler: deleteGlobalGameHandler,
	}
}

// WithReorderHandler enables the bulk reorder routes when set.
func (r *GameRouter) WithReorderHandler(handler *commands.ReorderTeacherGamesHandler) *GameRouter {
	r.reorderHandler = handler
	return r
}

// WithRBACEvaluator enables the RBAC permission gate on global-games mutations.
func (r *GameRouter) WithRBACEvaluator(evaluator *access.RBACPolicyEvaluator) *GameRouter {
	r.rbacEvaluator = evaluator
	return r
}

// requireGlobalGamesPermission gates global-games mutations: admin always passes;
// moderators only with the games:tune_levels RBAC permission enabled in the matrix.
func (r *GameRouter) requireGlobalGamesPermission(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		roleVal := c.Get("user_role")
		roleStr, _ := roleVal.(string)
		role := entities.UserRole(strings.ToLower(strings.TrimSpace(roleStr)))

		if role == entities.RoleAdmin {
			return next(c)
		}
		if role == entities.RoleModerator && (r.rbacEvaluator == nil || r.rbacEvaluator.IsAllowed(c.Request().Context(), role, access.PermGamesTuneLevels)) {
			return next(c)
		}
		return response.Fail(c, http.StatusForbidden, "No tienes permisos para realizar esta acción.")
	}
}

func (r *GameRouter) RegisterRoutes(
	v1 *echo.Group,
	authRequired echo.MiddlewareFunc,
	canTuneGames echo.MiddlewareFunc,
	adminOrModerator echo.MiddlewareFunc,
) {
	// Public global games catalog for authenticated users (students, teachers, admins)
	v1.GET("/games/global", r.ListGlobalGames, authRequired)

	// Global games management (platform-wide activities): staff roles may list;
	// mutations additionally require the games:tune_levels RBAC permission (moderators).
	v1.GET("/admin/games", r.ListAdminGames, authRequired, adminOrModerator)
	v1.POST("/admin/games", r.CreateAdminGame, authRequired, adminOrModerator, r.requireGlobalGamesPermission)
	if r.reorderHandler != nil {
		v1.POST("/admin/games/reorder", r.ReorderGames, authRequired, adminOrModerator, r.requireGlobalGamesPermission)
	}
	v1.PUT("/admin/games/:id", r.UpdateAdminGame, authRequired, adminOrModerator, r.requireGlobalGamesPermission)
	v1.DELETE("/admin/games/:id", r.DeleteAdminGame, authRequired, adminOrModerator, r.requireGlobalGamesPermission)

	group := v1.Group("/teacher/games")
	group.Use(authRequired, canTuneGames)

	group.POST("", r.CreateGame)
	if r.reorderHandler != nil {
		group.POST("/reorder", r.ReorderGames)
	}
	group.GET("", r.ListGames)
	group.GET("/global", r.ListGlobalGames)
	group.GET("/:id", r.GetGameDetail)
	group.PUT("/:id", r.UpdateGame)
	group.DELETE("/:id", r.DeleteGame)
}

type CreateGameRequest struct {
	CourseID              *string  `json:"course_id"`
	CategoryID            *string  `json:"category_id"`
	BaseArchetype         string   `json:"base_archetype"`
	Title                 string   `json:"title"`
	Description           *string  `json:"description"`
	Level                 string   `json:"level"`
	AccessTier            *string  `json:"access_tier"`
	TimeLimitSeconds      int      `json:"time_limit_seconds"`
	AllowedMistakes       int      `json:"allowed_mistakes"`
	RewardXP              int      `json:"reward_xp"`
	ItemCount             int      `json:"item_count"`
	SourceType            string   `json:"source_type"`
	SourceID              *string  `json:"source_id"`
	CustomWordsJSON       *string  `json:"custom_words_json"`
	IsPublishedStandalone *bool    `json:"is_published_standalone"`
	AudienceScope         *string  `json:"audience_scope"`
	AssignedCourseIDs     []string `json:"assigned_course_ids"`
	AssignedClassroomIDs  []string `json:"assigned_classroom_ids"`
}

type UpdateGameRequest struct {
	CourseID              *string   `json:"course_id"`
	CategoryID            *string   `json:"category_id"`
	BaseArchetype         string    `json:"base_archetype"`
	Title                 string    `json:"title"`
	Description           *string   `json:"description"`
	Level                 string    `json:"level"`
	AccessTier            *string   `json:"access_tier"`
	TimeLimitSeconds      int       `json:"time_limit_seconds"`
	AllowedMistakes       int       `json:"allowed_mistakes"`
	RewardXP              int       `json:"reward_xp"`
	ItemCount             int       `json:"item_count"`
	SourceType            string    `json:"source_type"`
	SourceID              *string   `json:"source_id"`
	CustomWordsJSON       *string   `json:"custom_words_json"`
	IsPublishedStandalone *bool     `json:"is_published_standalone"`
	IsActive              *bool     `json:"is_active"`
	AudienceScope         *string   `json:"audience_scope"`
	AssignedCourseIDs     *[]string `json:"assigned_course_ids"`
	AssignedClassroomIDs  *[]string `json:"assigned_classroom_ids"`
}

type ReorderGamesRequest struct {
	Items []commands.ReorderTeacherGameItem `json:"items"`
}

func (r *GameRouter) ReorderGames(c *echo.Context) error {
	if r.reorderHandler == nil {
		return response.Fail(c, http.StatusInternalServerError, "No se pudo reordenar el catálogo de juegos.")
	}
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	roleStr, _ := c.Get("user_role").(string)
	role := entities.UserRole(strings.ToLower(strings.TrimSpace(roleStr)))

	var req ReorderGamesRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	updated, err := r.reorderHandler.Handle(c.Request().Context(), commands.ReorderTeacherGamesCommand{
		Items:         req.Items,
		RequesterID:   userID,
		RequesterRole: role,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo reordenar el catálogo de juegos.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    map[string]any{"status": "reordered", "updated": updated},
	})
}

func (r *GameRouter) CreateGame(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	var req CreateGameRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}
	if strings.TrimSpace(req.SourceType) == "course_lesson" && req.SourceID != nil && strings.TrimSpace(*req.SourceID) != "" {
		return response.Fail(c, http.StatusBadRequest, "Crea la actividad desde la lección correspondiente.")
	}

	var accessTier entities.AccessTier
	if req.AccessTier != nil {
		accessTier = entities.AccessTier(*req.AccessTier)
	}

	isPublishedStandalone := false
	if req.IsPublishedStandalone != nil {
		isPublishedStandalone = *req.IsPublishedStandalone
	}
	audienceScope := "all_students"
	if req.AudienceScope != nil && strings.TrimSpace(*req.AudienceScope) != "" {
		audienceScope = strings.TrimSpace(*req.AudienceScope)
	}

	cmd := commands.CreateTeacherGameCommand{
		TeacherID:             userID,
		CourseID:              req.CourseID,
		CategoryID:            req.CategoryID,
		BaseArchetype:         req.BaseArchetype,
		Title:                 req.Title,
		Description:           req.Description,
		Level:                 req.Level,
		AccessTier:            accessTier,
		TimeLimitSeconds:      req.TimeLimitSeconds,
		AllowedMistakes:       req.AllowedMistakes,
		RewardXP:              req.RewardXP,
		ItemCount:             req.ItemCount,
		SourceType:            req.SourceType,
		SourceID:              req.SourceID,
		CustomWordsJSON:       req.CustomWordsJSON,
		IsPublishedStandalone: isPublishedStandalone,
		AudienceScope:         audienceScope,
		AssignedCourseIDs:     req.AssignedCourseIDs,
		AssignedClassroomIDs:  req.AssignedClassroomIDs,
	}

	game, err := r.createHandler.Handle(c.Request().Context(), cmd)
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo crear la actividad.", err)
	}

	return c.JSON(http.StatusCreated, map[string]any{
		"success": true,
		"data":    formatTeacherGameDTO(game),
	})
}

func (r *GameRouter) ListGames(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	games, err := r.listHandler.Handle(c.Request().Context(), queries.ListTeacherGamesQuery{
		TeacherID: userID,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar las actividades.", err)
	}

	payload := make([]map[string]any, 0, len(games))
	for _, g := range games {
		payload = append(payload, formatTeacherGameDTO(&g))
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    payload,
	})
}

// ListAdminGames handles GET /api/v1/admin/games (all teacher games across all authors)
func (r *GameRouter) ListAdminGames(c *echo.Context) error {
	games, err := r.listAdminGamesHandler.Handle(c.Request().Context(), queries.ListAdminGamesQuery{})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar las actividades globales.", err)
	}

	payload := make([]map[string]any, 0, len(games))
	for _, g := range games {
		payload = append(payload, formatTeacherGameDTO(&g))
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    payload,
	})
}

// ListGlobalGames handles GET /api/v1/teacher/games/global. Every instructor
// can read the platform catalog, but only administrators can modify it.
func (r *GameRouter) ListGlobalGames(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	games, err := r.listGlobalGamesHandler.Handle(c.Request().Context(), queries.ListGlobalGamesQuery{UserID: userID})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar los juegos globales.", err)
	}

	payload := make([]map[string]any, 0, len(games))
	for _, g := range games {
		payload = append(payload, formatTeacherGameDTO(&g))
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    payload,
	})
}

func (r *GameRouter) GetGameDetail(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	id := c.Param("id")
	if id == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la actividad.")
	}

	game, err := r.getHandler.Handle(c.Request().Context(), queries.GetTeacherGameDetailQuery{
		GameID:    id,
		TeacherID: userID,
	})
	if err != nil {
		return response.Error(c, http.StatusNotFound, "No se encontró la actividad.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    formatTeacherGameDTO(game),
	})
}

func (r *GameRouter) UpdateGame(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	id := c.Param("id")
	if id == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la actividad.")
	}

	var req UpdateGameRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	var accessTier *entities.AccessTier
	if req.AccessTier != nil {
		tier := entities.AccessTier(*req.AccessTier)
		accessTier = &tier
	}

	cmd := commands.UpdateTeacherGameCommand{
		GameID:                id,
		TeacherID:             userID,
		CourseID:              req.CourseID,
		CategoryID:            req.CategoryID,
		BaseArchetype:         req.BaseArchetype,
		Title:                 req.Title,
		Description:           req.Description,
		Level:                 req.Level,
		AccessTier:            accessTier,
		TimeLimitSeconds:      req.TimeLimitSeconds,
		AllowedMistakes:       req.AllowedMistakes,
		RewardXP:              req.RewardXP,
		ItemCount:             req.ItemCount,
		SourceType:            req.SourceType,
		SourceID:              req.SourceID,
		CustomWordsJSON:       req.CustomWordsJSON,
		IsPublishedStandalone: req.IsPublishedStandalone,
		IsActive:              req.IsActive,
		AudienceScope:         req.AudienceScope,
		AssignedCourseIDs:     req.AssignedCourseIDs,
		AssignedClassroomIDs:  req.AssignedClassroomIDs,
	}

	game, err := r.updateHandler.Handle(c.Request().Context(), cmd)
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo actualizar la actividad.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    formatTeacherGameDTO(game),
	})
}

func (r *GameRouter) DeleteGame(c *echo.Context) error {
	userID, ok := c.Get("user_id").(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	id := c.Param("id")
	if id == "" {
		return response.Fail(c, http.StatusBadRequest, "Falta el identificador de la actividad.")
	}

	result, err := r.deleteHandler.Handle(c.Request().Context(), commands.DeleteTeacherGameCommand{
		GameID:    id,
		TeacherID: userID,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo eliminar la actividad.", err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"message": "Actividad eliminada o archivada correctamente.",
		"data":    result,
	})
}
