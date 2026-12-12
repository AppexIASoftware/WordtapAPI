package repositories

import (
	"context"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// TeacherGameSortOrderUpdate carries one game's new catalog position.
type TeacherGameSortOrderUpdate struct {
	ID        string
	SortOrder int
}

// TeacherGameRepository define las operaciones de persistencia para actividades y minijuegos personalizados del docente.
type TeacherGameRepository interface {
	Create(ctx context.Context, game *entities.TeacherGame) error
	FindByID(ctx context.Context, id string) (*entities.TeacherGame, error)
	FindByTeacher(ctx context.Context, teacherID string) ([]entities.TeacherGame, error)
	FindGlobal(ctx context.Context) ([]entities.TeacherGame, error)
	FindGlobalForUser(ctx context.Context, userID string) ([]entities.TeacherGame, error)
	FindStandaloneByTeachers(ctx context.Context, teacherIDs []string) ([]entities.TeacherGame, error)
	FindStandaloneForStudent(ctx context.Context, teacherIDs []string, userID string) ([]entities.TeacherGame, error)
	FindCompletionsByUser(ctx context.Context, userID string, gameIDs []string) (map[string]entities.UserGameCompletion, error)
	FindAll(ctx context.Context) ([]entities.TeacherGame, error)
	Update(ctx context.Context, game *entities.TeacherGame) error
	Delete(ctx context.Context, id string) error
	CountLessonUsage(ctx context.Context, gameID string) (int, error)
	CountCompletions(ctx context.Context, gameID string) (int, error)
	// NextSortOrder returns the next free position in the global or teacher scope.
	NextSortOrder(ctx context.Context, accessTier entities.AccessTier, teacherID string, isGlobal, isStandalone bool) (int, error)
	// UpdateSortOrders atomically persists a batch of catalog positions.
	UpdateSortOrders(ctx context.Context, updates []TeacherGameSortOrderUpdate) error
}
