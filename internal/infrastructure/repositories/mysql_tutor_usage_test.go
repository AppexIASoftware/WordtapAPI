package repositories

import (
	"context"
	"database/sql/driver"
	"strings"
	"testing"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

func TestMySQLTutorUsageRepository_QueriesAndLocking(t *testing.T) {
	t.Run("quota inspection reads only the student's turn count", func(t *testing.T) {
		state := &mockDBState{
			onQuery: func(q string, args []driver.Value) (queryResponse, bool) {
				if !strings.Contains(q, "SELECT `turns_used` FROM `tutor_daily_usages`") ||
					len(args) < 2 || args[0] != "student-1" || args[1] != "2026-12-08" {
					t.Fatalf("unexpected quota query: %s (%v)", q, args)
				}
				return queryResponse{columns: []string{"turns_used"}, rows: [][]driver.Value{{int64(2)}}}, true
			},
		}

		repo := NewMySQLTutorUsageRepository(newLockingTestGormDB(t, state))
		got, err := repo.GetStudentTurnsUsed(context.Background(), "student-1", "2026-12-08")
		if err != nil || got != 2 || len(state.queries) != 1 {
			t.Fatalf("expected 2 turns from one lookup, got %d, %v (%d lookups)", got, err, len(state.queries))
		}
	})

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

	t.Run("ReserveTurn locks only the student row and increments __GLOBAL__ conditionally without SUM scan", func(t *testing.T) {
		state := &mockDBState{
			onQuery: func(q string, _ []driver.Value) (queryResponse, bool) {
				if strings.Contains(strings.ToUpper(q), "SUM(") {
					t.Fatalf("unexpected SUM() scan during ReserveTurn: %s", q)
				}
				if strings.Contains(q, "`tutor_daily_usages`") {
					return queryResponse{
						columns: []string{"user_id", "usage_date", "turns_used", "speech_used", "improvements_used"},
						rows:    [][]driver.Value{{"student-1", "2026-12-08", int64(0), int64(0), int64(0)}},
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
		if lockCount != 1 {
			t.Fatalf("expected 1 FOR UPDATE lock (student only), got %d", lockCount)
		}

		foundGlobalCapUpdate := false
		for _, ex := range state.execs {
			if strings.Contains(ex.sql, "tutor_daily_usages") && strings.Contains(ex.sql, "turns_used < ?") {
				foundGlobalCapUpdate = true
			}
		}
		if !foundGlobalCapUpdate {
			t.Fatalf("expected conditional global turns update, got execs=%+v", state.execs)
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
