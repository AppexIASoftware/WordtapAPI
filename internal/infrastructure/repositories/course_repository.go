package repositories

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

// MySQLCourseRepository implements CourseRepository using GORM and MySQL.
type MySQLCourseRepository struct {
	db *gorm.DB
}

// NewMySQLCourseRepository creates a new MySQL repository instance for courses.
func NewMySQLCourseRepository(db *gorm.DB) domainRepo.CourseRepository {
	return &MySQLCourseRepository{db: db}
}

// Create inserts a new course into the database.
func (r *MySQLCourseRepository) Create(ctx context.Context, course *entities.Course) error {
	return r.db.WithContext(ctx).Create(course).Error
}

// FindByAuthor returns all teacher-owned courses authored by a specific user.
func (r *MySQLCourseRepository) FindByAuthor(ctx context.Context, authorID string) ([]entities.Course, error) {
	courses := make([]entities.Course, 0)
	err := r.db.WithContext(ctx).
		Where("created_by = ? AND owner_type = ? AND origin_course_id IS NULL", authorID, entities.OwnerTypeTeacher).
		Preload("Author").
		Preload("Category").
		Preload("Lessons", func(db *gorm.DB) *gorm.DB {
			return db.Order("lessons.sort_order ASC, lessons.created_at ASC")
		}).
		Preload("Lessons.Items", func(db *gorm.DB) *gorm.DB {
			return db.Order("lesson_items.sort_order ASC")
		}).
		Preload("Lessons.Items.ContentBankItem").
		Order("created_at DESC").
		Find(&courses).Error
	if err != nil {
		return nil, err
	}
	return courses, nil
}

// FindPublished returns all published platform courses available for the public catalog.
func (r *MySQLCourseRepository) FindPublished(ctx context.Context) ([]entities.Course, error) {
	courses := make([]entities.Course, 0)
	err := r.db.WithContext(ctx).
		Where("status = ? AND owner_type = ?", entities.ContentStatusPublished, entities.OwnerTypePlatform).
		Preload("Author").
		Preload("Category").
		Preload("Lessons", func(db *gorm.DB) *gorm.DB {
			return db.Where("status = ?", entities.ContentStatusPublished).
				Order(accessTierOrder("lessons.access_tier") + ", lessons.sort_order ASC, lessons.created_at ASC")
		}).
		Order(accessTierOrder("access_tier") + ", sort_order ASC, created_at ASC").
		Find(&courses).Error
	if err != nil {
		return nil, err
	}
	populateCourseContentCounts(ctx, r.db, courses)
	return courses, nil
}

// FindAllByStatus returns courses filtered by publication status (admin scope).
// An empty status or ownerType leaves that dimension unfiltered.
func (r *MySQLCourseRepository) FindAllByStatus(ctx context.Context, status entities.ContentStatus, ownerType entities.OwnerType) ([]entities.Course, error) {
	courses := make([]entities.Course, 0)
	query := r.db.WithContext(ctx).Where("origin_course_id IS NULL")
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if ownerType != "" {
		query = query.Where("owner_type = ?", ownerType)
	}
	err := query.
		Preload("Author").
		Preload("Category").
		Preload("Lessons", func(db *gorm.DB) *gorm.DB {
			return db.Where("status = ?", entities.ContentStatusPublished).
				Order("lessons.sort_order ASC, lessons.created_at ASC")
		}).
		Order("created_at DESC").
		Find(&courses).Error
	if err != nil {
		return nil, err
	}
	return courses, nil
}

// FindAll returns all courses regardless of author or status (for admin management).
func (r *MySQLCourseRepository) FindAll(ctx context.Context) ([]entities.Course, error) {
	courses := make([]entities.Course, 0)
	err := r.db.WithContext(ctx).
		Where("origin_course_id IS NULL").
		Preload("Author").
		Preload("Category").
		Preload("Lessons", func(db *gorm.DB) *gorm.DB {
			return db.Order("lessons.sort_order ASC, lessons.created_at ASC")
		}).
		Preload("Lessons.Items", func(db *gorm.DB) *gorm.DB {
			return db.Order("lesson_items.sort_order ASC")
		}).
		Preload("Lessons.Items.ContentBankItem").
		Order("created_at DESC").
		Find(&courses).Error
	if err != nil {
		return nil, err
	}
	return courses, nil
}

// FindByID retrieves a single course by its ID.
func (r *MySQLCourseRepository) FindByID(ctx context.Context, id string) (*entities.Course, error) {
	var course entities.Course
	err := r.db.WithContext(ctx).
		Preload("Author").
		Preload("Category").
		Preload("Lessons", func(db *gorm.DB) *gorm.DB {
			return db.Order("lessons.sort_order ASC, lessons.created_at ASC")
		}).
		Preload("Lessons.Items", func(db *gorm.DB) *gorm.DB {
			return db.Order("lesson_items.sort_order ASC")
		}).
		Preload("Lessons.Items.ContentBankItem").
		Where("id = ?", id).
		First(&course).Error
	if err != nil {
		return nil, err
	}
	one := []entities.Course{course}
	populateCourseContentCounts(ctx, r.db, one)
	course = one[0]
	return &course, nil
}

// Update updates an existing course entity.
func (r *MySQLCourseRepository) Update(ctx context.Context, course *entities.Course) error {
	if err := r.db.WithContext(ctx).Save(course).Error; err != nil {
		return err
	}
	if course.Status == entities.ContentStatusPublished {
		_ = r.db.WithContext(ctx).Model(&entities.Lesson{}).
			Where("course_id = ? AND status = ?", course.ID, entities.ContentStatusDraft).
			Update("status", entities.ContentStatusPublished).Error
	}
	return nil
}

// Delete removes a course by its ID.
func (r *MySQLCourseRepository) Delete(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&entities.Course{}).Error
}

// catalogSortStep is the gap between catalog positions so a course can be
// inserted between two neighbours without renumbering the whole group.
const catalogSortStep = 10

// NextSortOrder returns the next free catalog position within the scope.
func (r *MySQLCourseRepository) NextSortOrder(ctx context.Context, ownerType entities.OwnerType, accessTier entities.AccessTier, authorID string) (int, error) {
	query := r.db.WithContext(ctx).
		Model(&entities.Course{}).
		Where("owner_type = ? AND access_tier = ?", ownerType, accessTier)
	if ownerType == entities.OwnerTypeTeacher && authorID != "" {
		query = query.Where("created_by = ?", authorID)
	}
	var maxOrder int
	if err := query.Select("COALESCE(MAX(sort_order), 0)").Scan(&maxOrder).Error; err != nil {
		return 0, err
	}
	return maxOrder + catalogSortStep, nil
}

// UpdateSortOrders atomically persists a batch of catalog positions.
func (r *MySQLCourseRepository) UpdateSortOrders(ctx context.Context, updates []domainRepo.CourseSortOrderUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	now := time.Now()
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, update := range updates {
			if err := tx.Model(&entities.Course{}).
				Where("id = ?", update.ID).
				Updates(map[string]any{
					"sort_order": update.SortOrder,
					"updated_at": now,
				}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
