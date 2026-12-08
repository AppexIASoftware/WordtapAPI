package repositories

import (
	"context"
	"database/sql/driver"
	"strings"
	"testing"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

func TestMySQLTutorUsageRepository_QueriesAndLocking(t *testing.T) {
	t.Run("ResolveStudentAccess combines entitlement lookup into one query", func(t *testing.T) {
		entQueries := 0
		state := &mockDBState{
			onQuery: func(q string, _ []driver.Value) (queryResponse, bool) {
				if strings.Contains(q, "`user_entitlements`") {
					entQueries++
					return queryResponse{
						columns: []string{"entitlement_type", "course_id"},
						rows:    [][]driver.Value{{string(entities.ProductTypeOneTimeCourse), "course-1"}},
					}, true
				}
				if strings.Contains(q, "`subscriptions`") {
					return queryResponse{
						columns: []string{"status"},
						rows:    [][]driver.Value{{"trialing"}},
					}, true
				}
				if strings.Contains(q, "classroom_enrollments") {
					return queryResponse{
						columns: []string{"count"},
						rows:    [][]driver.Value{{int64(1)}},
					}, true
				}
				return queryResponse{}, false
			},
		}

		repo := NewMySQLTutorUsageRepository(newLockingTestGormDB(t, state))
		access, err := repo.ResolveStudentAccess(context.Background(), "student-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if entQueries != 1 {
			t.Fatalf("expected 1 combined user_entitlements query, got %d", entQueries)
		}
		if !access.HasPurchasedCourse || !access.HasActiveSubscription || !access.IsTrialing || !access.HasActiveClassroom {
			t.Fatalf("unexpected access flags: %+v", access)
		}
	})

	t.Run("ReserveTurn locks student and __GLOBAL__ rows FOR UPDATE without SUM scan", func(t *testing.T) {
		state := &mockDBState{
			onQuery: func(q string, _ []driver.Value) (queryResponse, bool) {
				if strings.Contains(strings.ToUpper(q), "SUM(") {
					t.Fatalf("unexpected SUM() scan during ReserveTurn: %s", q)
				}
				if strings.Contains(q, "`tutor_daily_usages`") {
					return queryResponse{
						columns: []string{"user_id", "usage_date", "turns_used", "tokens_used", "speech_used", "improvements_used"},
						rows:    [][]driver.Value{{"student-1", "2026-12-08", int64(0), int64(0), int64(0), int64(0)}},
					}, true
				}
				return queryResponse{}, false
			},
		}

		repo := NewMySQLTutorUsageRepository(newLockingTestGormDB(t, state))
		pol := entities.DefaultTutorPolicy()
		err := repo.ReserveTurn(context.Background(), "student-1", "2026-12-08", pol.Tiers[entities.TutorTierFree], pol)
		if err != nil {
			t.Fatalf("unexpected ReserveTurn error: %v", err)
		}

		lockCount := 0
		for _, q := range state.queries {
			if strings.Contains(q.sql, "FOR UPDATE") {
				lockCount++
			}
		}
		if lockCount != 2 {
			t.Fatalf("expected 2 FOR UPDATE locks (student + __GLOBAL__), got %d", lockCount)
		}
	})

	t.Run("PruneUsageBefore deletes rows older than cutoff date", func(t *testing.T) {
		state := &mockDBState{}
		repo := NewMySQLTutorUsageRepository(newLockingTestGormDB(t, state))
		if _, err := repo.PruneUsageBefore(context.Background(), "2026-09-09"); err != nil {
			t.Fatalf("unexpected prune error: %v", err)
		}
		foundDelete := false
		for _, ex := range state.execs {
			if strings.Contains(ex.sql, "DELETE FROM `tutor_daily_usages`") && strings.Contains(ex.sql, "usage_date <") {
				foundDelete = true
			}
		}
		if !foundDelete {
			t.Fatalf("expected DELETE query on tutor_daily_usages, got execs=%+v", state.execs)
		}
	})
}
