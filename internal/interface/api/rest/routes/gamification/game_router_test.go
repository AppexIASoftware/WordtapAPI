package gamification_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	gameCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/gamification/commands"
	gameQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/gamification/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/security"
	restMiddleware "github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/middleware"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/gamification"
)

type mockGameRouterRepo struct {
	games []entities.TeacherGame
	usage map[string]int
}

func newMockGameRouterRepo() *mockGameRouterRepo {
	return &mockGameRouterRepo{
		games: make([]entities.TeacherGame, 0),
		usage: make(map[string]int),
	}
}

func (m *mockGameRouterRepo) Create(ctx context.Context, g *entities.TeacherGame) error {
	m.games = append(m.games, *g)
	return nil
}

func (m *mockGameRouterRepo) FindByID(ctx context.Context, id string) (*entities.TeacherGame, error) {
	for _, g := range m.games {
		if g.ID == id {
			return &g, nil
		}
	}
	return nil, nil
}

func (m *mockGameRouterRepo) FindByTeacher(ctx context.Context, teacherID string) ([]entities.TeacherGame, error) {
	var res []entities.TeacherGame
	for _, g := range m.games {
		if g.TeacherID == teacherID {
			res = append(res, g)
		}
	}
	return res, nil
}

func (m *mockGameRouterRepo) FindAll(ctx context.Context) ([]entities.TeacherGame, error) {
	return m.games, nil
}

func (m *mockGameRouterRepo) FindGlobal(ctx context.Context) ([]entities.TeacherGame, error) {
	var res []entities.TeacherGame
	for _, g := range m.games {
		if g.OwnerType == entities.OwnerTypePlatform {
			res = append(res, g)
		}
	}
	return res, nil
}

func (m *mockGameRouterRepo) FindGlobalForUser(ctx context.Context, userID string) ([]entities.TeacherGame, error) {
	return m.FindGlobal(ctx)
}
func (m *mockGameRouterRepo) FindStandaloneForStudent(ctx context.Context, teacherIDs []string, userID string) ([]entities.TeacherGame, error) {
	return m.FindStandaloneByTeachers(ctx, teacherIDs)
}
func (m *mockGameRouterRepo) FindCompletionsByUser(ctx context.Context, userID string, gameIDs []string) (map[string]entities.UserGameCompletion, error) {
	return map[string]entities.UserGameCompletion{}, nil
}
func (m *mockGameRouterRepo) FindStandaloneByTeachers(ctx context.Context, teacherIDs []string) ([]entities.TeacherGame, error) {
	teacherSet := make(map[string]bool)
	for _, id := range teacherIDs {
		teacherSet[id] = true
	}
	var res []entities.TeacherGame
	for _, g := range m.games {
		if teacherSet[g.TeacherID] && g.IsActive && g.IsPublishedStandalone {
			res = append(res, g)
		}
	}
	return res, nil
}

func (m *mockGameRouterRepo) Update(ctx context.Context, g *entities.TeacherGame) error {
	for i, existing := range m.games {
		if existing.ID == g.ID {
			m.games[i] = *g
			return nil
		}
	}
	return nil
}

func (m *mockGameRouterRepo) Delete(ctx context.Context, id string) error {
	for i, existing := range m.games {
		if existing.ID == id {
			m.games = append(m.games[:i], m.games[i+1:]...)
			return nil
		}
	}
	return nil
}

func (m *mockGameRouterRepo) CountLessonUsage(ctx context.Context, gameID string) (int, error) {
	return m.usage[gameID], nil
}

func (m *mockGameRouterRepo) CountCompletions(ctx context.Context, gameID string) (int, error) {
	return 0, nil
}

func (m *mockGameRouterRepo) NextSortOrder(_ context.Context, accessTier entities.AccessTier, teacherID string, isGlobal, isStandalone bool) (int, error) {
	maxOrder := 0
	for _, g := range m.games {
		if g.AccessTier != accessTier {
			continue
		}
		if isGlobal && !g.IsGlobal {
			continue
		}
		if !isGlobal && teacherID != "" && g.TeacherID != teacherID {
			continue
		}
		if !isGlobal && g.IsPublishedStandalone != isStandalone {
			continue
		}
		if g.SortOrder > maxOrder {
			maxOrder = g.SortOrder
		}
	}
	return maxOrder + 10, nil
}

func (m *mockGameRouterRepo) UpdateSortOrders(_ context.Context, updates []repositories.TeacherGameSortOrderUpdate) error {
	for _, update := range updates {
		for i := range m.games {
			if m.games[i].ID == update.ID {
				m.games[i].SortOrder = update.SortOrder
			}
		}
	}
	return nil
}

func setupGameRouter() (*echo.Echo, *mockGameRouterRepo) {
	e := echo.New()
	repo := newMockGameRouterRepo()

	createHandler := gameCmd.NewCreateTeacherGameHandler(repo)
	updateHandler := gameCmd.NewUpdateTeacherGameHandler(repo)
	deleteHandler := gameCmd.NewDeleteTeacherGameHandler(repo)
	listHandler := gameQuery.NewListTeacherGamesHandler(repo)
	getHandler := gameQuery.NewGetTeacherGameDetailHandler(repo)
	listAdminHandler := gameQuery.NewListAdminGamesHandler(repo)
	listGlobalHandler := gameQuery.NewListGlobalGamesHandler(repo)

	createGlobalHandler := gameCmd.NewCreateGlobalGameHandler(repo)
	updateGlobalHandler := gameCmd.NewUpdateGlobalGameHandler(repo)
	deleteGlobalHandler := gameCmd.NewDeleteGlobalGameHandler(repo)

	r := gamification.NewGameRouter(createHandler, updateHandler, deleteHandler, listHandler, getHandler, listAdminHandler, listGlobalHandler, createGlobalHandler, updateGlobalHandler, deleteGlobalHandler)

	v1 := e.Group("/api/v1")
	passMiddleware := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("user_id", "teacher-uuid-1")
			return next(c)
		}
	}
	r.RegisterRoutes(v1, passMiddleware, passMiddleware, passMiddleware)

	return e, repo
}

func TestGameRouter_Endpoints(t *testing.T) {
	e, repo := setupGameRouter()

	t.Run("POST /api/v1/teacher/games crea actividad", func(t *testing.T) {
		payload := map[string]any{
			"title":              "WordMatch Vocabulario",
			"base_archetype":     "match",
			"time_limit_seconds": 30,
			"reward_xp":          20,
		}
		body, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/teacher/games", bytes.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("código esperado %d, obtenido %d", http.StatusCreated, rec.Code)
		}

		var resp struct {
			Success bool           `json:"success"`
			Data    map[string]any `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("error decodificando respuesta: %v", err)
		}
		if resp.Data["access_tier"] != string(entities.AccessTierFree) {
			t.Errorf("access_tier esperado 'free', obtenido '%v'", resp.Data["access_tier"])
		}
	})

	t.Run("GET /api/v1/teacher/games lista actividades", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/teacher/games", nil)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("código esperado %d, obtenido %d", http.StatusOK, rec.Code)
		}
	})

	t.Run("GET /api/v1/teacher/games/global lists platform games", func(t *testing.T) {
		_ = repo.Create(context.Background(), &entities.TeacherGame{
			ID:        "game-global-1",
			TeacherID: "admin-root",
			Title:     "Juego Global",
			IsGlobal:  true,
			OwnerType: entities.OwnerTypePlatform,
		})

		req := httptest.NewRequest(http.MethodGet, "/api/v1/teacher/games/global", nil)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected %d, got %d. Body: %s", http.StatusOK, rec.Code, rec.Body.String())
		}

		var payload struct {
			Success bool             `json:"success"`
			Data    []map[string]any `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("failed to decode global games: %v", err)
		}
		if !payload.Success || len(payload.Data) != 1 {
			t.Fatalf("expected one global game, got %d", len(payload.Data))
		}
	})

	t.Run("PUT /api/v1/teacher/games/:id actualiza actividad", func(t *testing.T) {
		_ = repo.Create(context.Background(), &entities.TeacherGame{
			ID:        "game-test-1",
			TeacherID: "teacher-uuid-1",
			Title:     "Juego A",
		})

		updatePayload := map[string]any{
			"title":              "Juego Actualizado",
			"time_limit_seconds": 50,
		}
		body, _ := json.Marshal(updatePayload)

		req := httptest.NewRequest(http.MethodPut, "/api/v1/teacher/games/game-test-1", bytes.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("código esperado %d, obtenido %d", http.StatusOK, rec.Code)
		}
	})

	t.Run("DELETE /api/v1/teacher/games/:id elimina actividad", func(t *testing.T) {
		_ = repo.Create(context.Background(), &entities.TeacherGame{
			ID:        "game-test-2",
			TeacherID: "teacher-uuid-1",
			Title:     "Juego Para Borrar",
		})

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/teacher/games/game-test-2", nil)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("código esperado %d, obtenido %d", http.StatusOK, rec.Code)
		}
	})
}

func setupAdminGameRouter() (*echo.Echo, *security.JWTService, *mockGameRouterRepo) {
	e := echo.New()
	jwtSvc := security.NewJWTService("test-secret-key-32-bytes-minimum!", 15*time.Minute, time.Hour)

	repo := newMockGameRouterRepo()
	repo.games = append(repo.games, entities.TeacherGame{
		ID:        "game-admin-1",
		TeacherID: "teacher-uuid-1",
		Title:     "Juego Global",
	})

	createHandler := gameCmd.NewCreateTeacherGameHandler(repo)
	updateHandler := gameCmd.NewUpdateTeacherGameHandler(repo)
	deleteHandler := gameCmd.NewDeleteTeacherGameHandler(repo)
	listHandler := gameQuery.NewListTeacherGamesHandler(repo)
	getHandler := gameQuery.NewGetTeacherGameDetailHandler(repo)
	listAdminHandler := gameQuery.NewListAdminGamesHandler(repo)
	listGlobalHandler := gameQuery.NewListGlobalGamesHandler(repo)

	createGlobalHandler := gameCmd.NewCreateGlobalGameHandler(repo)
	updateGlobalHandler := gameCmd.NewUpdateGlobalGameHandler(repo)
	deleteGlobalHandler := gameCmd.NewDeleteGlobalGameHandler(repo)

	r := gamification.NewGameRouter(createHandler, updateHandler, deleteHandler, listHandler, getHandler, listAdminHandler, listGlobalHandler, createGlobalHandler, updateGlobalHandler, deleteGlobalHandler)

	authRequired := restMiddleware.RequireAuth(jwtSvc)
	rbacEval := access.NewRBACPolicyEvaluator(nil)
	canTuneGames := restMiddleware.RequirePermission(rbacEval, access.PermGamesTuneLevels)
	adminOrModerator := restMiddleware.RequireRole(entities.RoleAdmin, entities.RoleModerator)

	v1 := e.Group("/api/v1")
	r.WithRBACEvaluator(rbacEval).RegisterRoutes(v1, authRequired, canTuneGames, adminOrModerator)

	return e, jwtSvc, repo
}

func TestGameRouterRBAC_AdminGamesList(t *testing.T) {
	e, jwtSvc, _ := setupAdminGameRouter()

	teacherToken, _, _ := jwtSvc.GenerateAccessToken(&entities.User{
		ID:    "teacher-uuid-1",
		Email: "teacher@wordtap.app",
		Role:  entities.RoleInstructor,
	})
	modToken, _, _ := jwtSvc.GenerateAccessToken(&entities.User{
		ID:    "moderator-uuid-1",
		Email: "moderator@wordtap.app",
		Role:  entities.RoleModerator,
	})

	t.Run("teacher is rejected from the global games list (403)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/games", nil)
		req.Header.Set("Authorization", "Bearer "+teacherToken)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected %d for teacher, got %d", http.StatusForbidden, rec.Code)
		}
	})

	t.Run("moderator receives the global games list (200)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/games", nil)
		req.Header.Set("Authorization", "Bearer "+modToken)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected %d for moderator, got %d", http.StatusOK, rec.Code)
		}
	})

	t.Run("moderator with tune_levels permission creates a global game (201)", func(t *testing.T) {
		payload := map[string]any{
			"title":              "Global Moderador",
			"base_archetype":     "match",
			"time_limit_seconds": 30,
			"reward_xp":          25,
		}
		body, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/games", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+modToken)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected %d for moderator create, got %d. Body: %s", http.StatusCreated, rec.Code, rec.Body.String())
		}
	})

	t.Run("teacher still reads own games via /teacher/games (200)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/teacher/games", nil)
		req.Header.Set("Authorization", "Bearer "+teacherToken)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected %d for teacher own games, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
		}
	})

	t.Run("admin receives every game in the global list (200)", func(t *testing.T) {
		adminToken, _, _ := jwtSvc.GenerateAccessToken(&entities.User{
			ID:    "admin-root",
			Email: "admin@wordtap.app",
			Role:  entities.RoleAdmin,
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/games", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected %d for admin, got %d. Body: %s", http.StatusOK, rec.Code, rec.Body.String())
		}

		var payload struct {
			Success bool             `json:"success"`
			Data    []map[string]any `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("failed to decode global games list: %v", err)
		}
		if !payload.Success || len(payload.Data) == 0 {
			t.Fatalf("expected games in the global list, got %d", len(payload.Data))
		}
	})
}
