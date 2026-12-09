package queries_test

import (
	"context"
	"testing"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	lessonQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/lesson/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

func strPtr(value string) *string { return &value }

func newDetailHandler(lesson *entities.Lesson) *lessonQuery.GetLessonDetailHandler {
	return lessonQuery.NewGetLessonDetailHandler(detailRepo{lesson: lesson}).
		WithContentPolicy(access.NewContentPolicy(ownedPurchase{}, true))
}

func detailLesson(items []entities.LessonItem) *entities.Lesson {
	owner := "teacher"
	course := &entities.Course{ID: "course", OwnerType: entities.OwnerTypeTeacher, CreatedBy: &owner, Status: entities.ContentStatusPublished}
	return &entities.Lesson{
		ID: "lesson-1", CourseID: course.ID, Course: course,
		Status: entities.ContentStatusPublished, Items: items,
	}
}

func fetchItems(t *testing.T, lesson *entities.Lesson) []lessonQuery.LessonItemDTO {
	t.Helper()
	dto, err := newDetailHandler(lesson).Handle(context.Background(), lessonQuery.GetLessonDetailQuery{
		Identifier: "lesson-1", RequesterID: "teacher", RequesterRole: entities.RoleInstructor,
	})
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	return dto.Items
}

func TestLessonDetailResolvesVaultWordsWithPlainNote(t *testing.T) {
	lesson := detailLesson([]entities.LessonItem{
		{
			ID: "item-1", ContentText: strPtr("El verbo más importante"),
			ContentBankItem: &entities.ContentBankItem{
				ID: "cb-be", TargetText: "be", PromptText: "ser/estar",
				IPA: strPtr("/biː/"), Explanation: strPtr("El verbo más importante · \"I am happy\""),
			},
		},
	})
	items := fetchItems(t, lesson)
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %+v", items)
	}
	got := items[0]
	if got.Title != "be" || got.Translation != "ser/estar" {
		t.Fatalf("expected vault word resolved, got title=%q translation=%q", got.Title, got.Translation)
	}
	if got.Note != "El verbo más importante" {
		t.Fatalf("expected plain content text as note, got %q", got.Note)
	}
	if got.ExampleOrPronounce != "/biː/" {
		t.Fatalf("expected vault IPA as pronunciation, got %q", got.ExampleOrPronounce)
	}
	if got.BadgeValue != "1" {
		t.Fatalf("expected badge 1, got %q", got.BadgeValue)
	}
}

func TestLessonDetailVaultOnlyItemUsesExplanationAsNote(t *testing.T) {
	lesson := detailLesson([]entities.LessonItem{
		{
			ID: "item-1",
			ContentBankItem: &entities.ContentBankItem{
				ID: "cb-have", TargetText: "have", PromptText: "tener",
				Explanation: strPtr("Usado en tiempos perfectos"),
			},
		},
	})
	items := fetchItems(t, lesson)
	if len(items) != 1 || items[0].Title != "have" || items[0].Translation != "tener" {
		t.Fatalf("expected vault word, got %+v", items)
	}
	if items[0].Note != "Usado en tiempos perfectos" {
		t.Fatalf("expected explanation as note, got %q", items[0].Note)
	}
}

func TestLessonDetailInlineCardStillWorksAndVaultWinsForTerm(t *testing.T) {
	inline := `{"en":"written","es":"escrito","example":"It is written.","note":"Nota inline"}`
	lesson := detailLesson([]entities.LessonItem{
		{ID: "inline-only", ContentText: &inline},
		{
			ID: "vault-plus-inline", ContentText: strPtr(`{"note":"Nota del docente","example":"My vault example."}`),
			ContentBankItem: &entities.ContentBankItem{ID: "cb-run", TargetText: "run", PromptText: "correr"},
		},
	})
	items := fetchItems(t, lesson)
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %+v", items)
	}
	if items[0].Title != "written" || items[0].Translation != "escrito" ||
		items[0].ExampleOrPronounce != "It is written." || items[0].Note != "Nota inline" {
		t.Fatalf("inline card mismatch: %+v", items[0])
	}
	if items[1].Title != "run" || items[1].Translation != "correr" ||
		items[1].Note != "Nota del docente" || items[1].ExampleOrPronounce != "My vault example." {
		t.Fatalf("vault+inline mismatch: %+v", items[1])
	}
}

func TestLessonDetailMergesDuplicatedWordCards(t *testing.T) {
	inlineBe := `{"en":"be","es":"ser / estar","example":"I am happy today"}`
	lesson := detailLesson([]entities.LessonItem{
		{
			ID: "vault-be", ContentText: strPtr("El verbo más importante"),
			ContentBankItem: &entities.ContentBankItem{
				ID: "cb-be", TargetText: "be", PromptText: "ser / estar",
				IPA: strPtr("/biː/"),
			},
		},
		{ID: "inline-be", ContentText: &inlineBe},
		{
			ID:              "vault-have",
			ContentBankItem: &entities.ContentBankItem{ID: "cb-have", TargetText: "have", PromptText: "tener"},
		},
	})
	items := fetchItems(t, lesson)
	if len(items) != 2 {
		t.Fatalf("expected 2 merged cards, got %+v", items)
	}
	if items[0].Title != "be" || items[0].BadgeValue != "1" {
		t.Fatalf("expected merged be card first, got %+v", items[0])
	}
	if items[0].Note != "El verbo más importante" {
		t.Fatalf("expected note kept from vault item, got %q", items[0].Note)
	}
	if items[0].ExampleOrPronounce != "I am happy today" {
		t.Fatalf("expected example sentence to win over IPA, got %q", items[0].ExampleOrPronounce)
	}
	if items[1].Title != "have" || items[1].BadgeValue != "2" {
		t.Fatalf("expected have second numbered 2, got %+v", items[1])
	}
}

func TestLessonDetailSkipsFullyEmptyItemsAndRenumbers(t *testing.T) {
	lesson := detailLesson([]entities.LessonItem{
		{ID: "empty"},
		{
			ID:              "real",
			ContentBankItem: &entities.ContentBankItem{ID: "cb-go", TargetText: "go", PromptText: "ir"},
		},
	})
	items := fetchItems(t, lesson)
	if len(items) != 1 || items[0].ID != "real" || items[0].BadgeValue != "1" {
		t.Fatalf("expected only the real item numbered 1, got %+v", items)
	}
}
