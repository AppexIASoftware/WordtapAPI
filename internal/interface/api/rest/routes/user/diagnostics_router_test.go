package user

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	settingCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/platform_setting/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

type stubDiagRepo struct {
	diag              *domainRepo.AdminGlobalDiagnostics
	items             []domainRepo.AdminStudentVocabularyItem
	globalStumbles    *domainRepo.GlobalStumblesResult
	resolvedTargets   []string
	lastTargetArgs    [3]string
	lastStumblesQuery domainRepo.GlobalStumblesFilter
}

func (s *stubDiagRepo) ListGlobalStumbles(_ context.Context, filter domainRepo.GlobalStumblesFilter) (*domainRepo.GlobalStumblesResult, error) {
	s.lastStumblesQuery = filter
	return s.globalStumbles, nil
}

func (s *stubDiagRepo) ResolveGlobalReinforceTargets(_ context.Context, courseID, level, target string, _ []notificationdispatch.ReinforceTermInput) ([]string, error) {
	s.lastTargetArgs = [3]string{courseID, level, target}
	return s.resolvedTargets, nil
}

func (s *stubDiagRepo) ListStudentVocabulary(_ context.Context, studentID string, _ domainRepo.VocabularyFilterType, _ string, _, _ int) ([]domainRepo.AdminStudentVocabularyItem, int64, error) {
	if studentID != "stu-1" {
		return nil, 0, domainRepo.ErrStudentNotFound
	}
	return s.items, int64(len(s.items)), nil
}

func (s *stubDiagRepo) GetGlobalDiagnostics(_ context.Context, _ int) (*domainRepo.AdminGlobalDiagnostics, error) {
	return s.diag, nil
}

type stubDiagSettingRepo struct {
	data map[string]string
}

func (s *stubDiagSettingRepo) Get(_ context.Context, key string) (*entities.PlatformSetting, error) {
	v, ok := s.data[key]
	if !ok {
		return nil, nil
	}
	return &entities.PlatformSetting{Key: key, Value: v}, nil
}
func (s *stubDiagSettingRepo) Set(_ context.Context, key, val string) error {
	s.data[key] = val
	return nil
}
func (s *stubDiagSettingRepo) GetAll(_ context.Context) ([]entities.PlatformSetting, error) {
	return nil, nil
}

type stubReinforceStoreRoute struct{}

func (s *stubReinforceStoreRoute) ScheduleTermsForStudents(_ context.Context, studentIDs []string, terms []notificationdispatch.ReinforceTermInput, _ time.Time) (int, error) {
	return len(studentIDs) * len(terms), nil
}

func TestAdminDiagnosticsRouter(t *testing.T) {
	e := echo.New()
	v1 := e.Group("/api/v1")
	allow := func(next echo.HandlerFunc) echo.HandlerFunc { return next }
	forbidMod := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c.Request().Header.Get("X-Role") == "moderator" {
				return c.JSON(http.StatusForbidden, map[string]string{"error": "forbidden"})
			}
			return next(c)
		}
	}

	diagRepo := &stubDiagRepo{
		diag: &domainRepo.AdminGlobalDiagnostics{
			StudentsTracked: 8,
			TotalDueReviews: 24,
			Courses:         []domainRepo.GlobalStumbleCourseOption{{ID: "c-1", Title: "Inglés A1"}},
			CriticalTerms:   []domainRepo.AdminGlobalCriticalTerm{{Term: "through", FailRatePercent: 60}},
			AtRiskStudents:  []domainRepo.AdminAtRiskStudent{{ID: "stu-1", Name: "Ana", DueCount: 6}},
		},
		items: []domainRepo.AdminStudentVocabularyItem{{ID: "uv-1", Term: "through", Status: "difficult"}},
		globalStumbles: &domainRepo.GlobalStumblesResult{
			Terms:        []domainRepo.AdminGlobalCriticalTerm{{ItemID: "cb-1", ItemKind: "content_bank", Term: "backpack", FailRatePercent: 80}},
			Courses:      []domainRepo.GlobalStumbleCourseOption{{ID: "c-1", Title: "Inglés A1"}},
			TargetCounts: domainRepo.GlobalStumbleTargetCounts{All: 10, Struggling: 4},
			Threshold:    20,
		},
		resolvedTargets: []string{"stu-1", "stu-2"},
	}
	settingRepo := &stubDiagSettingRepo{data: map[string]string{}}
	reinforceHandler := notificationdispatch.NewReinforceStudentTermsHandler(&stubReinforceStoreRoute{}, nil, nil, nil)

	NewAdminDiagnosticsRouter(
		diagRepo,
		settingRepo,
		settingCmd.NewSetPlatformSettingHandler(settingRepo),
		reinforceHandler,
	).RegisterRoutes(v1, allow, allow, allow, forbidMod)

	t.Run("GET global diagnostics", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/students/diagnostics", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var diagResp struct {
			Diagnostics struct {
				Courses []domainRepo.GlobalStumbleCourseOption `json:"courses"`
			} `json:"diagnostics"`
			Policy entities.SM2Policy `json:"policy"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &diagResp); err != nil {
			t.Fatalf("unmarshal diagnostics: %v", err)
		}
		if len(diagResp.Diagnostics.Courses) != 1 || diagResp.Diagnostics.Courses[0].ID != "c-1" {
			t.Fatalf("expected diagnostics courses included, got %+v", diagResp.Diagnostics.Courses)
		}
	})

	t.Run("PUT sm2-policy forbidden for moderator, ok for admin", func(t *testing.T) {
		payload := `{"initial_ease_factor":2.6,"min_ease_factor":1.35,"first_interval_days":1,"second_interval_days":6,"critical_fail_threshold":40,"auto_reminder_enabled":true,"auto_reminder_min_due":4,"auto_reminder_cooldown_hours":24}`
		reqMod := httptest.NewRequest(http.MethodPut, "/api/v1/admin/students/sm2-policy", bytes.NewBufferString(payload))
		reqMod.Header.Set("Content-Type", "application/json")
		reqMod.Header.Set("X-Role", "moderator")
		recMod := httptest.NewRecorder()
		e.ServeHTTP(recMod, reqMod)
		if recMod.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for moderator, got %d", recMod.Code)
		}

		reqAdmin := httptest.NewRequest(http.MethodPut, "/api/v1/admin/students/sm2-policy", bytes.NewBufferString(payload))
		reqAdmin.Header.Set("Content-Type", "application/json")
		recAdmin := httptest.NewRecorder()
		e.ServeHTTP(recAdmin, reqAdmin)
		if recAdmin.Code != http.StatusOK {
			t.Fatalf("expected 200 for admin, got %d: %s", recAdmin.Code, recAdmin.Body.String())
		}
		var saved entities.SM2Policy
		_ = json.Unmarshal(recAdmin.Body.Bytes(), &saved)
		if saved.AutoReminderMinDue != 4 {
			t.Fatalf("expected min_due=4, got %+v", saved)
		}
	})

	t.Run("GET vocabulary and POST reinforce", func(t *testing.T) {
		reqV := httptest.NewRequest(http.MethodGet, "/api/v1/admin/students/stu-1/vocabulary", nil)
		recV := httptest.NewRecorder()
		e.ServeHTTP(recV, reqV)
		if recV.Code != http.StatusOK {
			t.Fatalf("expected 200 vocabulary, got %d", recV.Code)
		}

		reqR := httptest.NewRequest(http.MethodPost, "/api/v1/admin/students/stu-1/reinforce", bytes.NewBufferString(`{"terms":[{"term":"through"}],"game_key":"scramble"}`))
		reqR.Header.Set("Content-Type", "application/json")
		recR := httptest.NewRecorder()
		e.ServeHTTP(recR, reqR)
		if recR.Code != http.StatusOK {
			t.Fatalf("expected 200 reinforce, got %d: %s", recR.Code, recR.Body.String())
		}
	})

	t.Run("GET stumbles and POST bulk reinforce with filters", func(t *testing.T) {
		reqS := httptest.NewRequest(http.MethodGet, "/api/v1/admin/students/stumbles?course_id=c-1&level=a1&min_fail=20", nil)
		recS := httptest.NewRecorder()
		e.ServeHTTP(recS, reqS)
		if recS.Code != http.StatusOK {
			t.Fatalf("expected 200 stumbles, got %d: %s", recS.Code, recS.Body.String())
		}
		if diagRepo.lastStumblesQuery.CourseID != "c-1" || diagRepo.lastStumblesQuery.Level != "a1" || diagRepo.lastStumblesQuery.MinFailRate != 20 {
			t.Fatalf("unexpected stumbles filter: %+v", diagRepo.lastStumblesQuery)
		}
		var stumblesResp domainRepo.GlobalStumblesResult
		if err := json.Unmarshal(recS.Body.Bytes(), &stumblesResp); err != nil {
			t.Fatalf("unmarshal stumbles: %v", err)
		}
		if stumblesResp.Policy == nil || stumblesResp.Policy.CriticalFailThreshold <= 0 {
			t.Fatalf("expected policy embedded in stumbles response, got %+v", stumblesResp.Policy)
		}

		reqB := httptest.NewRequest(
			http.MethodPost,
			"/api/v1/admin/students/reinforce",
			bytes.NewBufferString(`{"terms":[{"item_id":"cb-1","term":"backpack"}],"course_id":"c-1","level":"a1","target":"struggling","game_key":"speed"}`),
		)
		reqB.Header.Set("Content-Type", "application/json")
		recB := httptest.NewRecorder()
		e.ServeHTTP(recB, reqB)
		if recB.Code != http.StatusOK {
			t.Fatalf("expected 200 bulk reinforce, got %d: %s", recB.Code, recB.Body.String())
		}
		if diagRepo.lastTargetArgs != [3]string{"c-1", "a1", "struggling"} {
			t.Fatalf("unexpected target args: %v", diagRepo.lastTargetArgs)
		}
	})
}
