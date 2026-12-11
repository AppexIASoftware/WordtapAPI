package commands_test

import (
	"context"
	"strings"
	"testing"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/gamification/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

func reorderGameFixture(id, title, teacherID string, tier entities.AccessTier, isGlobal bool, sortOrder int) entities.TeacherGame {
	owner := entities.OwnerTypeTeacher
	if isGlobal {
		owner = entities.OwnerTypePlatform
	}
	return entities.TeacherGame{
		ID: id, Title: title, TeacherID: teacherID, AccessTier: tier,
		OwnerType: owner, IsGlobal: isGlobal, IsActive: true, SortOrder: sortOrder,
	}
}

func TestReorderTeacherGames(t *testing.T) {
	admin := "admin-1"
	teacher := "teacher-1"

	t.Run("admin swaps global positions", func(t *testing.T) {
		repo := newMockTeacherGameRepo()
		repo.games = []entities.TeacherGame{
			reorderGameFixture("a", "Juego A", admin, entities.AccessTierFree, true, 10),
			reorderGameFixture("b", "Juego B", admin, entities.AccessTierFree, true, 20),
		}
		handler := commands.NewReorderTeacherGamesHandler(repo)
		updated, err := handler.Handle(context.Background(), commands.ReorderTeacherGamesCommand{
			Items: []commands.ReorderTeacherGameItem{
				{ID: "b", SortOrder: 10},
				{ID: "a", SortOrder: 20},
			},
			RequesterID: admin, RequesterRole: entities.RoleAdmin,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if updated != 2 || repo.games[0].SortOrder != 20 || repo.games[1].SortOrder != 10 {
			t.Fatalf("expected swapped positions, got updated=%d games=%+v", updated, repo.games)
		}
	})

	t.Run("teacher swaps own positions", func(t *testing.T) {
		repo := newMockTeacherGameRepo()
		repo.games = []entities.TeacherGame{
			reorderGameFixture("a", "Juego A", teacher, entities.AccessTierFree, false, 10),
			reorderGameFixture("b", "Juego B", teacher, entities.AccessTierFree, false, 20),
		}
		handler := commands.NewReorderTeacherGamesHandler(repo)
		updated, err := handler.Handle(context.Background(), commands.ReorderTeacherGamesCommand{
			Items: []commands.ReorderTeacherGameItem{
				{ID: "b", SortOrder: 10},
				{ID: "a", SortOrder: 20},
			},
			RequesterID: teacher, RequesterRole: entities.RoleInstructor,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if updated != 2 || repo.games[0].SortOrder != 20 || repo.games[1].SortOrder != 10 {
			t.Fatalf("expected swapped positions, got updated=%d games=%+v", updated, repo.games)
		}
	})

	t.Run("teacher cannot reorder another teacher's game", func(t *testing.T) {
		repo := newMockTeacherGameRepo()
		repo.games = []entities.TeacherGame{
			reorderGameFixture("a", "Juego ajeno", "teacher-2", entities.AccessTierFree, false, 10),
		}
		handler := commands.NewReorderTeacherGamesHandler(repo)
		_, err := handler.Handle(context.Background(), commands.ReorderTeacherGamesCommand{
			Items:         []commands.ReorderTeacherGameItem{{ID: "a", SortOrder: 20}},
			RequesterID:   teacher,
			RequesterRole: entities.RoleInstructor,
		})
		if err == nil || repo.games[0].SortOrder != 10 {
			t.Fatalf("expected rejection without writes, got err=%v sort=%d", err, repo.games[0].SortOrder)
		}
	})

	t.Run("admin cannot reorder teacher games", func(t *testing.T) {
		repo := newMockTeacherGameRepo()
		repo.games = []entities.TeacherGame{
			reorderGameFixture("a", "Juego docente", teacher, entities.AccessTierFree, false, 10),
		}
		handler := commands.NewReorderTeacherGamesHandler(repo)
		_, err := handler.Handle(context.Background(), commands.ReorderTeacherGamesCommand{
			Items:         []commands.ReorderTeacherGameItem{{ID: "a", SortOrder: 20}},
			RequesterID:   admin,
			RequesterRole: entities.RoleAdmin,
		})
		if err == nil || repo.games[0].SortOrder != 10 {
			t.Fatalf("expected rejection without writes, got err=%v sort=%d", err, repo.games[0].SortOrder)
		}
	})

	t.Run("duplicate position inside the batch is rejected", func(t *testing.T) {
		repo := newMockTeacherGameRepo()
		repo.games = []entities.TeacherGame{
			reorderGameFixture("a", "Juego A", admin, entities.AccessTierFree, true, 10),
			reorderGameFixture("b", "Juego B", admin, entities.AccessTierFree, true, 20),
		}
		handler := commands.NewReorderTeacherGamesHandler(repo)
		_, err := handler.Handle(context.Background(), commands.ReorderTeacherGamesCommand{
			Items: []commands.ReorderTeacherGameItem{
				{ID: "a", SortOrder: 10},
				{ID: "b", SortOrder: 10},
			},
			RequesterID: admin, RequesterRole: entities.RoleAdmin,
		})
		if err == nil || repo.games[0].SortOrder != 10 || repo.games[1].SortOrder != 20 {
			t.Fatalf("expected duplicate rejection without writes, got err=%v games=%+v", err, repo.games)
		}
	})

	t.Run("position held outside the batch is rejected naming holder", func(t *testing.T) {
		repo := newMockTeacherGameRepo()
		repo.games = []entities.TeacherGame{
			reorderGameFixture("a", "Juego A", admin, entities.AccessTierFree, true, 30),
			reorderGameFixture("d", "Juego ocupado", admin, entities.AccessTierFree, true, 10),
		}
		handler := commands.NewReorderTeacherGamesHandler(repo)
		_, err := handler.Handle(context.Background(), commands.ReorderTeacherGamesCommand{
			Items:         []commands.ReorderTeacherGameItem{{ID: "a", SortOrder: 10}},
			RequesterID:   admin,
			RequesterRole: entities.RoleAdmin,
		})
		if err == nil || !strings.Contains(err.Error(), "Juego ocupado") {
			t.Fatalf("expected conflict naming holder, got err=%v", err)
		}
	})

	t.Run("same number is allowed across standalone and lesson-only buckets", func(t *testing.T) {
		repo := newMockTeacherGameRepo()
		standalone := reorderGameFixture("s", "Juego aula", teacher, entities.AccessTierFree, false, 30)
		standalone.IsPublishedStandalone = true
		lessonOnly := reorderGameFixture("l", "Juego lección", teacher, entities.AccessTierFree, false, 30)
		repo.games = []entities.TeacherGame{standalone, lessonOnly}
		handler := commands.NewReorderTeacherGamesHandler(repo)
		updated, err := handler.Handle(context.Background(), commands.ReorderTeacherGamesCommand{
			Items: []commands.ReorderTeacherGameItem{
				{ID: "s", SortOrder: 10},
				{ID: "l", SortOrder: 10},
			},
			RequesterID: teacher, RequesterRole: entities.RoleInstructor,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if updated != 2 || repo.games[0].SortOrder != 10 || repo.games[1].SortOrder != 10 {
			t.Fatalf("expected both at 10, got updated=%d games=%+v", updated, repo.games)
		}
	})

	t.Run("student role is rejected", func(t *testing.T) {
		repo := newMockTeacherGameRepo()
		repo.games = []entities.TeacherGame{
			reorderGameFixture("a", "Juego A", admin, entities.AccessTierFree, true, 10),
		}
		handler := commands.NewReorderTeacherGamesHandler(repo)
		_, err := handler.Handle(context.Background(), commands.ReorderTeacherGamesCommand{
			Items:         []commands.ReorderTeacherGameItem{{ID: "a", SortOrder: 20}},
			RequesterID:   "student-1",
			RequesterRole: entities.RoleStudent,
		})
		if err == nil {
			t.Fatal("expected role rejection, got nil")
		}
	})
}
