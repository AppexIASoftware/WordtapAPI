package teacher

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	infraRepo "github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/repositories"
)

type stubTeacherStudentRepo struct {
	allowed map[string]bool
	detail  *domainRepo.AdminStudentDetail
}

func (s *stubTeacherStudentRepo) HasStudent(_ context.Context, teacherID, studentID string) (bool, error) {
	return s.allowed[teacherID+":"+studentID], nil
}

func (s *stubTeacherStudentRepo) GetScopedDetail(_ context.Context, teacherID, studentID string) (*domainRepo.AdminStudentDetail, error) {
	if !s.allowed[teacherID+":"+studentID] {
		return nil, infraRepo.ErrTeacherStudentForbidden
	}
	return s.detail, nil
}

type stubScopedVocabTeacherRepo struct {
	*stubTeacherStudentRepo
	gotTeacherID string
	gotCourseID  string
}

func (s *stubScopedVocabTeacherRepo) ListScopedVocabulary(_ context.Context, teacherID, _, courseID string, _ domainRepo.VocabularyFilterType, _ string, _, _ int) ([]domainRepo.AdminStudentVocabularyItem, int64, []infraRepo.TeacherCourseOption, error) {
	s.gotTeacherID = teacherID
	s.gotCourseID = courseID
	return []domainRepo.AdminStudentVocabularyItem{{ID: "uv-scoped", Term: "course-word", Status: "learning"}}, 1, []infraRepo.TeacherCourseOption{{ID: "c-1", Title: "Curso 1"}}, nil
}

type stubTeacherDiagRepo struct{}

func (s *stubTeacherDiagRepo) ListStudentVocabulary(_ context.Context, _ string, _ domainRepo.VocabularyFilterType, _ string, _, _ int) ([]domainRepo.AdminStudentVocabularyItem, int64, error) {
	return []domainRepo.AdminStudentVocabularyItem{{ID: "uv-1", Term: "through", Status: "difficult"}}, 1, nil
}
func (s *stubTeacherDiagRepo) GetGlobalDiagnostics(_ context.Context, _ int) (*domainRepo.AdminGlobalDiagnostics, error) {
	return &domainRepo.AdminGlobalDiagnostics{}, nil
}

type stubTeacherReinforceStore struct{}

func (s *stubTeacherReinforceStore) ScheduleTermsForStudents(_ context.Context, studentIDs []string, terms []notificationdispatch.ReinforceTermInput, _ time.Time) (int, error) {
	return len(studentIDs) * len(terms), nil
}

func TestTeacherStudentDetailRouter(t *testing.T) {
	withUser := func(uid string) echo.MiddlewareFunc {
		return func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set("user_id", uid)
				c.Set("user_role", "instructor")
				return next(c)
			}
		}
	}
	allow := func(next echo.HandlerFunc) echo.HandlerFunc { return next }

	repo := &stubTeacherStudentRepo{
		allowed: map[string]bool{"t-1:stu-1": true},
		detail:  &domainRepo.AdminStudentDetail{ID: "stu-1", Name: "Ana", Email: "ana@example.com"},
	}
	handler := notificationdispatch.NewReinforceStudentTermsHandler(&stubTeacherReinforceStore{}, nil, nil, nil)
	router := NewStudentDetailRouter(repo, &stubTeacherDiagRepo{}, handler)

	t.Run("rejects student outside teacher classroom IDOR", func(t *testing.T) {
		e := echo.New()
		router.RegisterRoutes(e.Group("/api/v1"), withUser("t-other"), allow, allow)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/teacher/students/stu-1", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("returns detail, vocabulary, and reinforce for enrolled student", func(t *testing.T) {
		e := echo.New()
		router.RegisterRoutes(e.Group("/api/v1"), withUser("t-1"), allow, allow)

		reqD := httptest.NewRequest(http.MethodGet, "/api/v1/teacher/students/stu-1", nil)
		recD := httptest.NewRecorder()
		e.ServeHTTP(recD, reqD)
		if recD.Code != http.StatusOK {
			t.Fatalf("expected 200 detail, got %d", recD.Code)
		}

		reqV := httptest.NewRequest(http.MethodGet, "/api/v1/teacher/students/stu-1/vocabulary", nil)
		recV := httptest.NewRecorder()
		e.ServeHTTP(recV, reqV)
		if recV.Code != http.StatusOK {
			t.Fatalf("expected 200 vocabulary, got %d", recV.Code)
		}

		reqR := httptest.NewRequest(http.MethodPost, "/api/v1/teacher/students/stu-1/reinforce", bytes.NewBufferString(`{"terms":[{"term":"through"}]}`))
		reqR.Header.Set("Content-Type", "application/json")
		recR := httptest.NewRecorder()
		e.ServeHTTP(recR, reqR)
		if recR.Code != http.StatusOK {
			t.Fatalf("expected 200 reinforce, got %d: %s", recR.Code, recR.Body.String())
		}
	})

	t.Run("prefers course-scoped vocabulary reader when implemented", func(t *testing.T) {
		scopedRepo := &stubScopedVocabTeacherRepo{stubTeacherStudentRepo: repo}
		scopedRouter := NewStudentDetailRouter(scopedRepo, &stubTeacherDiagRepo{}, handler)
		e := echo.New()
		scopedRouter.RegisterRoutes(e.Group("/api/v1"), withUser("t-1"), allow, allow)

		reqV := httptest.NewRequest(http.MethodGet, "/api/v1/teacher/students/stu-1/vocabulary?course_id=c-1", nil)
		recV := httptest.NewRecorder()
		e.ServeHTTP(recV, reqV)
		if recV.Code != http.StatusOK || scopedRepo.gotTeacherID != "t-1" || scopedRepo.gotCourseID != "c-1" {
			t.Fatalf("expected 200 with teacherID=t-1 courseID=c-1, got code=%d teacherID=%q courseID=%q", recV.Code, scopedRepo.gotTeacherID, scopedRepo.gotCourseID)
		}
	})
}
