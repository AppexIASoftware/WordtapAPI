package classroom_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/classroom"
)

type stubReinforceStoreClassroom struct{ called int }

func (s *stubReinforceStoreClassroom) ScheduleTermsForStudents(_ context.Context, studentIDs []string, terms []notificationdispatch.ReinforceTermInput, _ time.Time) (int, error) {
	s.called++
	return len(studentIDs) * len(terms), nil
}

func TestClassroomReinforcementRouter(t *testing.T) {
	e := echo.New()
	v1 := e.Group("/api/v1")

	withTeacher := func(tid string) echo.MiddlewareFunc {
		return func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Set("user_id", tid)
				c.Set("user_role", "instructor")
				return next(c)
			}
		}
	}
	allow := func(next echo.HandlerFunc) echo.HandlerFunc { return next }

	repo := &mockClassroomRepoForBroadcastRoute{
		classroom: &entities.Classroom{ID: "cls-1", Name: "Ingles A1", TeacherID: "teacher-1"},
		enrollments: []entities.ClassroomEnrollment{
			{ClassroomID: "cls-1", StudentID: "stu-1"},
			{ClassroomID: "cls-1", StudentID: "stu-2"},
		},
	}
	store := &stubReinforceStoreClassroom{}
	handler := notificationdispatch.NewReinforceStudentTermsHandler(store, nil, nil, nil)
	router := classroom.NewReinforcementRouter(repo, handler)

	t.Run("rejects another teacher IDOR", func(t *testing.T) {
		router.RegisterRoutes(v1, withTeacher("other-teacher"), allow)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/teacher/classrooms/cls-1/reinforce", bytes.NewBufferString(`{"terms":[{"term":"through"}]}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("schedules terms for classroom students", func(t *testing.T) {
		e2 := echo.New()
		v1b := e2.Group("/api/v1")
		router.RegisterRoutes(v1b, withTeacher("teacher-1"), allow)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/teacher/classrooms/cls-1/reinforce", bytes.NewBufferString(`{"terms":[{"term":"through"},{"term":"get up"}]}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e2.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if store.called != 1 {
			t.Fatalf("expected store called once, got %d", store.called)
		}
	})
}
