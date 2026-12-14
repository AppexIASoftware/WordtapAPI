package audit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	auditCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/audit/commands"
	auditQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/audit/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

type stubAuditRepo struct {
	logs    []entities.AuditLog
	reports []entities.ContentReport
	// owners maps report ID to its teacher owner; absent/empty means platform-owned.
	owners map[string]string
}

func (s *stubAuditRepo) CreateAuditLog(_ context.Context, log *entities.AuditLog) error {
	s.logs = append(s.logs, *log)
	return nil
}

func (s *stubAuditRepo) ListAuditLogs(_ context.Context, filter repositories.AuditLogFilter) ([]entities.AuditLog, int64, error) {
	return s.logs, int64(len(s.logs)), nil
}

func (s *stubAuditRepo) ListContentReports(_ context.Context, status string, limit, offset int, scope repositories.ContentReportScope, ownerUserID string) ([]entities.ContentReport, int64, error) {
	filtered := make([]entities.ContentReport, 0, len(s.reports))
	for _, report := range s.reports {
		owner := s.owners[report.ID]
		switch scope {
		case repositories.ContentReportScopeTeacher:
			if owner == "" || owner != ownerUserID {
				continue
			}
		case repositories.ContentReportScopePlatform:
			if owner != "" {
				continue
			}
		}
		filtered = append(filtered, report)
	}
	return filtered, int64(len(filtered)), nil
}

func (s *stubAuditRepo) ResolveContentReportOwner(_ context.Context, reportID string) (string, bool, error) {
	if owner := s.owners[reportID]; owner != "" {
		return owner, false, nil
	}
	return "", true, nil
}

func (s *stubAuditRepo) GetContentReportByID(_ context.Context, id string) (*entities.ContentReport, error) {
	for i := range s.reports {
		if s.reports[i].ID == id {
			return &s.reports[i], nil
		}
	}
	return nil, echo.ErrNotFound
}

func (s *stubAuditRepo) UpdateContentReportStatus(_ context.Context, id, status, resolvedBy string, resolvedAt *time.Time) (*entities.ContentReport, error) {
	for i := range s.reports {
		if s.reports[i].ID == id {
			s.reports[i].Status = status
			s.reports[i].ResolvedBy = &resolvedBy
			s.reports[i].ResolvedAt = resolvedAt
			return &s.reports[i], nil
		}
	}
	return nil, echo.ErrNotFound
}

func (s *stubAuditRepo) CreateContentReport(_ context.Context, report *entities.ContentReport) error {
	if report.ID == "" {
		report.ID = "rep-new"
	}
	s.reports = append(s.reports, *report)
	return nil
}

func (s *stubAuditRepo) GetAuditSummary(_ context.Context) (repositories.AuditSummary, error) {
	return repositories.AuditSummary{
		TotalEvents:  int64(len(s.logs)),
		TotalReports: int64(len(s.reports)),
	}, nil
}

func TestAuditRouterEndpoints(t *testing.T) {
	repo := &stubAuditRepo{
		logs: []entities.AuditLog{{ID: "log-1", Action: "COURSE_APPROVE", EntityType: "course", Changes: "{}"}},
		reports: []entities.ContentReport{{ID: "rep-1", Reason: "Pronunciación incorrecta", Status: "open"}},
	}

	e := echo.New()
	v1 := e.Group("/api/v1")
	allow := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("user_id", "admin-1")
			c.Set("user_role", "admin")
			return next(c)
		}
	}

	r := NewAuditRouter(
		auditQuery.NewListAuditLogsHandler(repo),
		auditQuery.NewListContentReportsHandler(repo),
		auditCmd.NewDecideContentReportHandler(repo),
		auditCmd.NewCreateContentReportHandler(repo),
	)
	r.RegisterRoutes(v1, allow, allow)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit-logs", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for audit-logs, got %d: %s", rec.Code, rec.Body.String())
	}

	reqDecide := httptest.NewRequest(http.MethodPost, "/api/v1/admin/content-reports/rep-1/decision", strings.NewReader(`{"status":"resolved"}`))
	reqDecide.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	recDecide := httptest.NewRecorder()
	e.ServeHTTP(recDecide, reqDecide)
	if recDecide.Code != http.StatusOK {
		t.Fatalf("expected 200 for report decision, got %d: %s", recDecide.Code, recDecide.Body.String())
	}
	var decided entities.ContentReport
	if err := json.Unmarshal(recDecide.Body.Bytes(), &decided); err != nil || decided.Status != "resolved" {
		t.Fatalf("expected resolved report, got %+v, err=%v", decided, err)
	}
	if len(repo.logs) != 2 {
		t.Fatalf("expected audit log created on report decision, got %d logs", len(repo.logs))
	}
}

func withUser(userID, role string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("user_id", userID)
			c.Set("user_role", role)
			return next(c)
		}
	}
}

func TestAuditRouterTeacherReportsScope(t *testing.T) {
	repo := &stubAuditRepo{
		reports: []entities.ContentReport{
			{ID: "rep-own", LessonID: stringPtr("lesson-own"), Reason: "Error", Status: "open"},
			{ID: "rep-other", LessonID: stringPtr("lesson-other"), Reason: "Error", Status: "open"},
			{ID: "rep-platform", Reason: "Error", Status: "open"},
		},
		owners: map[string]string{
			"rep-own":   "teacher-1",
			"rep-other": "teacher-2",
		},
	}

	e := echo.New()
	v1 := e.Group("/api/v1")
	teacher := withUser("teacher-1", "instructor")
	r := NewAuditRouter(
		auditQuery.NewListAuditLogsHandler(repo),
		auditQuery.NewListContentReportsHandler(repo),
		auditCmd.NewDecideContentReportHandler(repo),
		auditCmd.NewCreateContentReportHandler(repo),
	)
	r.RegisterRoutes(v1, teacher, teacher)

	decide := func(e *echo.Echo, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"status":"resolved"}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	t.Run("teacher lists only own reports", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/teacher/content-reports", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for teacher list, got %d: %s", rec.Code, rec.Body.String())
		}
		var res struct {
			Items []entities.ContentReport `json:"items"`
			Total int64                    `json:"total"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("decode teacher list: %v", err)
		}
		if res.Total != 1 || len(res.Items) != 1 || res.Items[0].ID != "rep-own" {
			t.Fatalf("expected only rep-own in teacher scope, got %+v", res)
		}
	})

	t.Run("teacher decides own report but not foreign or platform ones", func(t *testing.T) {
		if rec := decide(e, "/api/v1/teacher/content-reports/rep-own/decision"); rec.Code != http.StatusOK {
			t.Fatalf("expected 200 deciding own report, got %d: %s", rec.Code, rec.Body.String())
		}
		if rec := decide(e, "/api/v1/teacher/content-reports/rep-other/decision"); rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 deciding foreign report, got %d: %s", rec.Code, rec.Body.String())
		}
		if rec := decide(e, "/api/v1/teacher/content-reports/rep-platform/decision"); rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 deciding platform report as teacher, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("staff cannot decide teacher-owned reports and does not see them", func(t *testing.T) {
		e2 := echo.New()
		v1Admin := e2.Group("/api/v1")
		admin := withUser("admin-1", "admin")
		r2 := NewAuditRouter(
			auditQuery.NewListAuditLogsHandler(repo),
			auditQuery.NewListContentReportsHandler(repo),
			auditCmd.NewDecideContentReportHandler(repo),
			auditCmd.NewCreateContentReportHandler(repo),
		)
		r2.RegisterRoutes(v1Admin, admin, admin)

		if rec := decide(e2, "/api/v1/admin/content-reports/rep-other/decision"); rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for admin deciding teacher report, got %d: %s", rec.Code, rec.Body.String())
		}
		if rec := decide(e2, "/api/v1/admin/content-reports/rep-platform/decision"); rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for admin deciding platform report, got %d: %s", rec.Code, rec.Body.String())
		}

		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/content-reports", nil)
		rec := httptest.NewRecorder()
		e2.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for admin list, got %d: %s", rec.Code, rec.Body.String())
		}
		var res struct {
			Total int64 `json:"total"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("decode admin list: %v", err)
		}
		if res.Total != 1 {
			t.Fatalf("expected only the platform report in admin scope, got total=%d", res.Total)
		}
	})

	t.Run("teacher routes reject non-instructor actors", func(t *testing.T) {
		e3 := echo.New()
		v1Student := e3.Group("/api/v1")
		student := withUser("student-1", "student")
		r3 := NewAuditRouter(
			auditQuery.NewListAuditLogsHandler(repo),
			auditQuery.NewListContentReportsHandler(repo),
			auditCmd.NewDecideContentReportHandler(repo),
			auditCmd.NewCreateContentReportHandler(repo),
		)
		r3.RegisterRoutes(v1Student, student, student)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/teacher/content-reports", nil)
		rec := httptest.NewRecorder()
		e3.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for student on teacher list, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func stringPtr(value string) *string {
	return &value
}
