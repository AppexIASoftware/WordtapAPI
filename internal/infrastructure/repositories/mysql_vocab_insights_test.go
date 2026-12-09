package repositories

import (
	"context"
	"strings"
	"testing"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

func TestDedupeReviewInsightItemsKeepsFirstPerItem(t *testing.T) {
	items := []domainRepo.ReviewInsightItem{
		{ItemID: "cb-1", ItemKind: "content_bank", Term: "be"},
		{ItemID: "cb-2", ItemKind: "content_bank", Term: "say"},
		{ItemID: "cb-1", ItemKind: "content_bank", Term: "be duplicado"},
		{ItemID: "cb-1", ItemKind: "vocabulary", Term: "be vocab"},
	}
	got := dedupeReviewInsightItems(items)
	if len(got) != 3 {
		t.Fatalf("expected 3 unique items, got %d: %+v", len(got), got)
	}
	if got[0].Term != "be" || got[2].Term != "be vocab" {
		t.Fatalf("expected first occurrence per kind:id kept, got %+v", got)
	}
}

func TestClassifyMasteryState(t *testing.T) {
	if got := classifyMasteryState(true, 1.5, 3, 7, 4); got != "mastered" {
		t.Fatalf("expected mastered when rep>=3 and interval>=7, got %s", got)
	}
	if got := classifyMasteryState(true, 2.5, 1, 1, 1); got != "reinforce" {
		t.Fatalf("expected reinforce for is_difficult, got %s", got)
	}
	if got := classifyMasteryState(false, 2.5, 1, 1, 0); got != "learning" {
		t.Fatalf("expected learning, got %s", got)
	}
}

func TestVocabInsightsAndCourseCountsSQL(t *testing.T) {
	state := &stubSQLState{}
	db := openStubMySQLGORM(t, state)

	courses := []entities.Course{
		{
			ID: "c-1",
			Lessons: []entities.Lesson{
				{ID: "l-1"},
			},
		},
	}
	populateCourseContentCounts(context.Background(), db, courses)

	vocabRepo := NewMySQLUserVocabularyRepository(db)
	if _, err := vocabRepo.GetReviewInsights(context.Background(), domainRepo.ReviewInsightsQueryOptions{
		UserID:   "stu-1",
		Filter:   domainRepo.ReviewFilterDifficult,
		CourseID: "c-1",
		Limit:    20,
	}); err != nil {
		t.Fatalf("GetReviewInsights failed: %v", err)
	}

	joined := strings.Join(state.queries, "\n")
	for _, want := range []string{"lesson_items", "lesson_games", "user_vocabularies uv", "cbi.ip_a"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in executed SQL, got:\n%s", want, joined)
		}
	}
}
