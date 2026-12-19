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

// @Schema PostAdminGamesReorderResponse {"properties":{"data":{"properties":{"status":{"type":"string"},"updated":{"type":"integer"}},"type":"object"},"success":{"type":"boolean"}},"type":"object"}
// @Operation post /api/v1/admin/games/reorder {"tags":["Minijuegos y progreso"],"summary":"Reordenar admin/games/reorder","description":"Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/gamification/game_router.go:ReorderGames`.","operationId":"post_api_v1_admin_games_reorder","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostAdminGamesReorderResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}},"requestBody":{"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostAdminGamesReorderRequest"}}}}}
// @Operation post /api/v1/teacher/games/reorder {"tags":["Minijuegos y progreso"],"summary":"Reordenar teacher/games/reorder","description":"Acceso: sesión Bearer requerida. Requiere permiso de calibración de minijuegos. Implementación: `internal/interface/api/rest/routes/gamification/game_router.go:ReorderGames`.","operationId":"post_api_v1_teacher_games_reorder","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostAdminGamesReorderResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}},"requestBody":{"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostAdminGamesReorderRequest"}}}}}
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

// @Schema PostTeacherGamesRequest {"type":"object","properties":{"course_id":{"type":"string","nullable":true},"category_id":{"type":"string","nullable":true},"base_archetype":{"type":"string"},"title":{"type":"string"},"description":{"type":"string","nullable":true},"level":{"type":"string"},"access_tier":{"type":"string","nullable":true},"time_limit_seconds":{"type":"integer"},"allowed_mistakes":{"type":"integer"},"reward_xp":{"type":"integer"},"item_count":{"type":"integer"},"source_type":{"type":"string"},"source_id":{"type":"string","nullable":true},"custom_words_json":{"type":"string","nullable":true},"is_published_standalone":{"type":"boolean","nullable":true},"audience_scope":{"type":"string","nullable":true},"assigned_course_ids":{"type":"array","items":{"type":"string"}},"assigned_classroom_ids":{"type":"array","items":{"type":"string"}}}}
// @Operation post /api/v1/teacher/games {"tags":["Minijuegos y progreso"],"summary":"Crear teacher/games","description":"Acceso: sesión Bearer requerida. Requiere permiso de calibración de minijuegos. Implementación: `internal/interface/api/rest/routes/gamification/game_router.go:CreateGame`.","operationId":"post_api_v1_teacher_games","security":[{"BearerAuth":[]}],"responses":{"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"properties":{"data":{"additionalProperties":{},"nullable":true,"type":"object"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}},"requestBody":{"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostTeacherGamesRequest"}}}}}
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

// @Operation get /api/v1/teacher/games {"tags":["Minijuegos y progreso"],"summary":"Listar teacher/games","description":"Acceso: sesión Bearer requerida. Requiere permiso de calibración de minijuegos. Implementación: `internal/interface/api/rest/routes/gamification/game_router.go:ListGames`.","operationId":"get_api_v1_teacher_games","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"items":{"additionalProperties":{},"nullable":true,"type":"object"},"nullable":true,"type":"array"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}}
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
// @Operation get /api/v1/admin/games {"tags":["Minijuegos y progreso"],"summary":"Listar admin/games","description":"Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/gamification/game_router.go:ListAdminGames`.","operationId":"get_api_v1_admin_games","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"items":{"additionalProperties":{},"nullable":true,"type":"object"},"nullable":true,"type":"array"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}}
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
// @Operation get /api/v1/games/global {"tags":["Minijuegos y progreso"],"summary":"Listar games/global","description":"Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/gamification/game_router.go:ListGlobalGames`.","operationId":"get_api_v1_games_global","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"items":{"additionalProperties":{},"nullable":true,"type":"object"},"nullable":true,"type":"array"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}}
// @Operation get /api/v1/teacher/games/global {"tags":["Minijuegos y progreso"],"summary":"Listar teacher/games/global","description":"Acceso: sesión Bearer requerida. Requiere permiso de calibración de minijuegos. Implementación: `internal/interface/api/rest/routes/gamification/game_router.go:ListGlobalGames`.","operationId":"get_api_v1_teacher_games_global","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"items":{"additionalProperties":{},"nullable":true,"type":"object"},"nullable":true,"type":"array"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}}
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

// @Operation get /api/v1/teacher/games/{id} {"tags":["Minijuegos y progreso"],"summary":"Consultar teacher/games/{id}","description":"Acceso: sesión Bearer requerida. Requiere permiso de calibración de minijuegos. Implementación: `internal/interface/api/rest/routes/gamification/game_router.go:GetGameDetail`.","operationId":"get_api_v1_teacher_games_id","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"additionalProperties":{},"nullable":true,"type":"object"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."}},"parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]}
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

// @Schema PutTeacherGamesByIdRequest {"type":"object","properties":{"course_id":{"type":"string","nullable":true},"category_id":{"type":"string","nullable":true},"base_archetype":{"type":"string"},"title":{"type":"string"},"description":{"type":"string","nullable":true},"level":{"type":"string"},"access_tier":{"type":"string","nullable":true},"time_limit_seconds":{"type":"integer"},"allowed_mistakes":{"type":"integer"},"reward_xp":{"type":"integer"},"item_count":{"type":"integer"},"source_type":{"type":"string"},"source_id":{"type":"string","nullable":true},"custom_words_json":{"type":"string","nullable":true},"is_published_standalone":{"type":"boolean","nullable":true},"is_active":{"type":"boolean","nullable":true},"audience_scope":{"type":"string","nullable":true},"assigned_course_ids":{"type":"array","items":{"type":"string"},"nullable":true},"assigned_classroom_ids":{"type":"array","items":{"type":"string"},"nullable":true}}}
// @Operation put /api/v1/teacher/games/{id} {"tags":["Minijuegos y progreso"],"summary":"Actualizar teacher/games/{id}","description":"Acceso: sesión Bearer requerida. Requiere permiso de calibración de minijuegos. Implementación: `internal/interface/api/rest/routes/gamification/game_router.go:UpdateGame`.","operationId":"put_api_v1_teacher_games_id","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"additionalProperties":{},"nullable":true,"type":"object"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}},"parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}],"requestBody":{"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PutTeacherGamesByIdRequest"}}}}}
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

// @Schema DeleteTeacherGamesByIdResponse {"properties":{"data":{"nullable":true,"properties":{"archived":{"type":"boolean"},"completions_count":{"type":"integer"},"usage_count":{"type":"integer"}},"title":"DeleteTeacherGameResult","type":"object"},"message":{"type":"string"},"success":{"type":"boolean"}},"type":"object"}
// @Operation delete /api/v1/teacher/games/{id} {"tags":["Minijuegos y progreso"],"summary":"Eliminar teacher/games/{id}","description":"Acceso: sesión Bearer requerida. Requiere permiso de calibración de minijuegos. Implementación: `internal/interface/api/rest/routes/gamification/game_router.go:DeleteGame`.","operationId":"delete_api_v1_teacher_games_id","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/DeleteTeacherGamesByIdResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}},"parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]}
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
