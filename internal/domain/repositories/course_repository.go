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
	// NextSortOrder returns the next free catalog position (max + step) within
	// the owner/access-tier scope. authorID scopes teacher-owned courses and
	// is ignored for platform courses.
	NextSortOrder(ctx context.Context, ownerType entities.OwnerType, accessTier entities.AccessTier, authorID string) (int, error)
	// UpdateSortOrders atomically persists a batch of catalog positions.
	UpdateSortOrders(ctx context.Context, updates []CourseSortOrderUpdate) error
}
