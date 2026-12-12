package repositories

import (
	"context"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// LessonRepository define el contrato de persistencia para lecciones y contenido didáctico.
type LessonRepository interface {
	FindByIDOrSlug(ctx context.Context, identifier string) (*entities.Lesson, error)
	FindByCourseID(ctx context.Context, courseID string) ([]entities.Lesson, error)
	FindByID(ctx context.Context, id string) (*entities.Lesson, error)
	Create(ctx context.Context, lesson *entities.Lesson) error
	Update(ctx context.Context, lesson *entities.Lesson) error
	Delete(ctx context.Context, id string) error
	SaveItem(ctx context.Context, item *entities.LessonItem) error
	DeleteItem(ctx context.Context, lessonID, itemID string) error
}

// LessonDraftCloneRepository is an optional capability implemented by the MySQL
// lesson repository: origin lookups for draft-clone lessons/items. Lookups are
// scoped to the destination course/lesson because several clones (pending
// draft, baseline snapshot) can share the same origin IDs.
type LessonDraftCloneRepository interface {
	FindByOriginID(ctx context.Context, originLessonID string, courseID string) (*entities.Lesson, error)
	FindItemByOriginID(ctx context.Context, originItemID string, lessonID string) (*entities.LessonItem, error)
}
