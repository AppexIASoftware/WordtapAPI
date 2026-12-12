package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

func taggedSlug(base string, tag string) string {
	suffix := "-" + tag + "-" + uuid.NewString()[:8]
	if len(base)+len(suffix) > 200 {
		base = base[:200-len(suffix)]
	}
	if base == "" {
		base = "curso"
	}
	return base + suffix
}

func draftSlug(base string) string {
	return taggedSlug(base, "borrador")
}

func loadCourseWithContent(ctx context.Context, db *gorm.DB, courseID string) (*entities.Course, error) {
	var course entities.Course
	err := db.WithContext(ctx).
		Preload("Author").
		Preload("Category").
		Preload("Lessons", func(db *gorm.DB) *gorm.DB {
			return db.Order("lessons.sort_order ASC, lessons.created_at ASC")
		}).
		Preload("Lessons.Items", func(db *gorm.DB) *gorm.DB {
			return db.Order("lesson_items.sort_order ASC")
		}).
		Preload("Lessons.Items.ContentBankItem").
		Where("id = ?", courseID).
		First(&course).Error
	if err != nil {
		return nil, err
	}
	return &course, nil
}

// cloneCourseTx copies a course (lessons, items, lesson-game links) into a new
// row with origin mappings, inside the caller's transaction.
func cloneCourseTx(tx *gorm.DB, sourceID string, originID string, status entities.ContentStatus, tag string) (*entities.Course, error) {
	var source entities.Course
	if err := tx.
		Preload("Lessons", func(db *gorm.DB) *gorm.DB {
			return db.Order("lessons.sort_order ASC, lessons.created_at ASC")
		}).
		Preload("Lessons.Items", func(db *gorm.DB) *gorm.DB {
			return db.Order("lesson_items.sort_order ASC")
		}).
		Where("id = ?", sourceID).
		First(&source).Error; err != nil {
		return nil, err
	}

	now := time.Now()
	draft := source
	draft.ID = uuid.NewString()
	draft.Slug = taggedSlug(source.Slug, tag)
	draft.Status = status
	origin := originID
	draft.OriginCourseID = &origin
	draft.CreatedAt = now
	draft.UpdatedAt = now
	draft.Author = nil
	draft.Category = nil
	draft.Lessons = nil
	draft.WordsCount = 0
	draft.HasPendingDraft = false
	if err := tx.Create(&draft).Error; err != nil {
		return nil, err
	}

	for _, lesson := range source.Lessons {
		cloneLesson := lesson
		origLessonID := lesson.ID
		cloneLesson.ID = uuid.NewString()
		cloneLesson.CourseID = draft.ID
		cloneLesson.OriginLessonID = &origLessonID
		cloneLesson.Slug = taggedSlug(lesson.Slug, tag)
		cloneLesson.UpdatedAt = now
		cloneLesson.Course = nil
		cloneLesson.Category = nil
		cloneLesson.Items = nil
		cloneLesson.WordsCount = 0
		cloneLesson.LinkedGamesCount = 0
		if err := tx.Create(&cloneLesson).Error; err != nil {
			return nil, err
		}

		for _, item := range lesson.Items {
			cloneItem := item
			origItemID := item.ID
			cloneItem.ID = uuid.NewString()
			cloneItem.LessonID = cloneLesson.ID
			cloneItem.OriginItemID = &origItemID
			cloneItem.Lesson = nil
			cloneItem.ContentBankItem = nil
			if err := tx.Create(&cloneItem).Error; err != nil {
				return nil, err
			}
		}

		var links []entities.LessonGame
		if err := tx.Where("lesson_id = ?", lesson.ID).Find(&links).Error; err != nil {
			return nil, err
		}
		for _, link := range links {
			cloneLink := link
			cloneLink.ID = uuid.NewString()
			cloneLink.LessonID = cloneLesson.ID
			cloneLink.Lesson = nil
			cloneLink.TeacherGame = nil
			if err := tx.Create(&cloneLink).Error; err != nil {
				return nil, err
			}
		}
	}
	return &draft, nil
}

func findCourseByOriginStatus(ctx context.Context, db *gorm.DB, originCourseID string, statuses []entities.ContentStatus) (*entities.Course, error) {
	var course entities.Course
	err := db.WithContext(ctx).
		Preload("Author").
		Preload("Category").
		Preload("Lessons", func(db *gorm.DB) *gorm.DB {
			return db.Order("lessons.sort_order ASC, lessons.created_at ASC")
		}).
		Preload("Lessons.Items", func(db *gorm.DB) *gorm.DB {
			return db.Order("lesson_items.sort_order ASC")
		}).
		Preload("Lessons.Items.ContentBankItem").
		Where("origin_course_id = ? AND status IN ?", originCourseID, statuses).
		Order("created_at DESC").
		First(&course).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	one := []entities.Course{course}
	populateCourseContentCounts(ctx, db, one)
	course = one[0]
	return &course, nil
}

// FindPendingDraft returns the unpublished draft clone of a published course, or nil when none exists.
func (r *MySQLCourseRepository) FindPendingDraft(ctx context.Context, originCourseID string) (*entities.Course, error) {
	return findCourseByOriginStatus(ctx, r.db, originCourseID, []entities.ContentStatus{entities.ContentStatusDraft, entities.ContentStatusInReview})
}

// FindContentSnapshot returns the baseline content copy of a draft course, or nil when none exists.
func (r *MySQLCourseRepository) FindContentSnapshot(ctx context.Context, originCourseID string) (*entities.Course, error) {
	return findCourseByOriginStatus(ctx, r.db, originCourseID, []entities.ContentStatus{entities.ContentStatusSnapshot})
}

// ClonePublishedCourse creates the draft clone of a published course (idempotent):
// lessons, items and lesson-game links are copied preserving origin mappings.
func (r *MySQLCourseRepository) ClonePublishedCourse(ctx context.Context, published *entities.Course) (*entities.Course, error) {
	var draft *entities.Course
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing entities.Course
		existingErr := tx.Where("origin_course_id = ? AND status IN ?", published.ID, []entities.ContentStatus{entities.ContentStatusDraft, entities.ContentStatusInReview}).First(&existing).Error
		if existingErr == nil {
			draft = &existing
			return nil
		}
		if !errors.Is(existingErr, gorm.ErrRecordNotFound) {
			return existingErr
		}
		clone, err := cloneCourseTx(tx, published.ID, published.ID, entities.ContentStatusDraft, "borrador")
		if err != nil {
			return err
		}
		draft = clone
		return nil
	})
	if err != nil {
		return nil, err
	}
	return draft, nil
}

// ReplaceContentSnapshot deletes any previous baseline copy of the course and
// snapshots its current content as the new baseline for future diffs.
func (r *MySQLCourseRepository) ReplaceContentSnapshot(ctx context.Context, course *entities.Course) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := deleteContentSnapshotsTx(tx, course.ID); err != nil {
			return err
		}
		_, err := cloneCourseTx(tx, course.ID, course.ID, entities.ContentStatusSnapshot, "base")
		return err
	})
}

func deleteContentSnapshotsTx(tx *gorm.DB, originCourseID string) error {
	var snapshotIDs []string
	if err := tx.Model(&entities.Course{}).
		Where("origin_course_id = ? AND status = ?", originCourseID, entities.ContentStatusSnapshot).
		Pluck("id", &snapshotIDs).Error; err != nil {
		return err
	}
	for _, snapshotID := range snapshotIDs {
		if err := discardDraftCloneTx(tx, snapshotID); err != nil {
			return err
		}
	}
	return nil
}

// ensureContentSnapshotTx creates the baseline copy when absent (keeping the
// existing one otherwise), inside the caller's transaction.
func ensureContentSnapshotTx(tx *gorm.DB, courseID string) error {
	var existing entities.Course
	err := tx.Where("origin_course_id = ? AND status = ?", courseID, entities.ContentStatusSnapshot).First(&existing).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	_, err = cloneCourseTx(tx, courseID, courseID, entities.ContentStatusSnapshot, "base")
	return err
}
