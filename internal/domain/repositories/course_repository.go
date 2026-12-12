package repositories

import (
	"context"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// CourseSortOrderUpdate carries one course's new catalog position.
type CourseSortOrderUpdate struct {
	ID        string
	SortOrder int
}

// CourseRepository defines persistence operations for course management.
type CourseRepository interface {
	Create(ctx context.Context, course *entities.Course) error
	FindByAuthor(ctx context.Context, authorID string) ([]entities.Course, error)
	FindPublished(ctx context.Context) ([]entities.Course, error)
	FindAll(ctx context.Context) ([]entities.Course, error)
	FindAllByStatus(ctx context.Context, status entities.ContentStatus, ownerType entities.OwnerType) ([]entities.Course, error)
	FindByID(ctx context.Context, id string) (*entities.Course, error)
	Update(ctx context.Context, course *entities.Course) error
	Delete(ctx context.Context, id string) error
	// Next free catalog position in scope; authorID only scopes teacher courses.
	NextSortOrder(ctx context.Context, ownerType entities.OwnerType, accessTier entities.AccessTier, authorID string) (int, error)
	// UpdateSortOrders atomically persists a batch of catalog positions.
	UpdateSortOrders(ctx context.Context, updates []CourseSortOrderUpdate) error
}

// CourseDraftCloneRepository is an optional capability implemented by the MySQL
// course repository: unpublished draft clones of published courses. Handlers
// type-assert it so lightweight fakes keep working without the capability.
type CourseDraftCloneRepository interface {
	// FindPendingDraft returns the unpublished draft clone of a published course, or nil when none exists.
	FindPendingDraft(ctx context.Context, originCourseID string) (*entities.Course, error)
	// ClonePublishedCourse creates (or returns the existing) draft clone of a published course.
	ClonePublishedCourse(ctx context.Context, published *entities.Course) (*entities.Course, error)
	// FindContentSnapshot returns the baseline content copy of a draft course, or nil when none exists.
	FindContentSnapshot(ctx context.Context, originCourseID string) (*entities.Course, error)
	// ReplaceContentSnapshot deletes the previous baseline copy and snapshots the course's current content.
	ReplaceContentSnapshot(ctx context.Context, course *entities.Course) error
}
