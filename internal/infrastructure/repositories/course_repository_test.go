package repositories

import (
	"context"
	"strings"
	"testing"
)

func TestFindPublishedOrdersByTierSortOrderAndCreatedAtAsc(t *testing.T) {
	state := &stubSQLState{}
	db := openStubMySQLGORM(t, state)
	repo := NewMySQLCourseRepository(db)

	if _, err := repo.FindPublished(context.Background()); err != nil {
		t.Fatalf("FindPublished failed: %v", err)
	}

	joined := strings.Join(state.queries, "\n")
	if !strings.Contains(joined, "sort_order ASC, created_at ASC") {
		t.Fatalf("expected FindPublished to order by sort_order ASC, created_at ASC; got:\n%s", joined)
	}
}
