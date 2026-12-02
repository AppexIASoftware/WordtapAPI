package repositories

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
)

func TestScheduleTermsForStudentsEmptyInputs(t *testing.T) {
	state := &stubSQLState{}
	db := openStubMySQLGORM(t, state)
	store := NewMySQLReinforceStore(db)

	scheduled, err := store.ScheduleTermsForStudents(context.Background(), []string{"stu-1"}, nil, time.Now().UTC())
	if err != nil || scheduled != 0 {
		t.Fatalf("expected 0, nil for empty terms; got scheduled=%d err=%v", scheduled, err)
	}
	if len(state.queries) != 0 {
		t.Fatalf("expected zero SQL queries for empty terms, got %d", len(state.queries))
	}
}

func TestResolveTermsBatchUsesBatchedLookups(t *testing.T) {
	state := &stubSQLState{}
	db := openStubMySQLGORM(t, state)
	store := NewMySQLReinforceStore(db)

	_ = store.resolveTermsBatch(context.Background(), []notificationdispatch.ReinforceTermInput{
		{ItemID: "cb-1", ItemKind: "content_bank", Term: "ruler"},
		{ItemID: "cb-2", ItemKind: "content_bank", Term: "notebook"},
		{Term: "pen"},
	})

	joined := strings.Join(state.queries, "\n")
	if !strings.Contains(joined, "content_bank_items") || !strings.Contains(joined, "vocabulary_items") {
		t.Fatalf("expected batched lookups on content_bank_items & vocabulary_items, got:\n%s", joined)
	}
	if len(state.queries) > 4 {
		t.Fatalf("expected <=4 batched SQL queries regardless of term count, got %d", len(state.queries))
	}
}
