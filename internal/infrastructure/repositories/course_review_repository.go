package repositories

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

type MySQLCourseReviewRepository struct{ db *gorm.DB }

const courseReviewReviewerAssociation = "ReviewerAdmin"

func NewMySQLCourseReviewRepository(db *gorm.DB) *MySQLCourseReviewRepository {
	return &MySQLCourseReviewRepository{db: db}
}

func (r *MySQLCourseReviewRepository) ListDecided(ctx context.Context) ([]entities.CourseReviewRequest, error) {
	items := make([]entities.CourseReviewRequest, 0)
	err := r.db.WithContext(ctx).Preload("Course").Preload("Course.Author").Preload("Instructor").Preload(courseReviewReviewerAssociation).
		Where("status IN ?", []entities.CourseReviewStatus{entities.CourseReviewStatusApproved, entities.CourseReviewStatusChangesRequested, entities.CourseReviewStatusRejected, entities.CourseReviewStatusWithdrawn}).
		Order("reviewed_at DESC").Order("id DESC").Find(&items).Error
	return items, err
}

func (r *MySQLCourseReviewRepository) CreateSubmission(ctx context.Context, request *entities.CourseReviewRequest) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if request.DraftCourseID != nil {
			// Draft-clone submission: the published course stays live until approval;
			// only the clone moves to in_review so further edits are blocked.
			var draft entities.Course
			if err := tx.Where("id = ? AND origin_course_id = ? AND status = ?", *request.DraftCourseID, request.CourseID, entities.ContentStatusDraft).First(&draft).Error; err != nil {
				return errors.New("draft clone is unavailable for submission")
			}
			res := tx.Model(&entities.Course{}).Where("id = ?", draft.ID).Updates(map[string]any{"status": entities.ContentStatusInReview, "updated_at": request.SubmittedAt})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return errors.New("draft clone is unavailable for submission")
			}
			return tx.Create(request).Error
		}
		result := tx.Model(&entities.Course{}).Where("id = ? AND created_by = ? AND status IN (?)", request.CourseID, request.InstructorID, []entities.ContentStatus{entities.ContentStatusDraft, entities.ContentStatusPublished}).Updates(map[string]any{"status": entities.ContentStatusInReview, "updated_at": request.SubmittedAt})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("course is unavailable for submission")
		}
		return tx.Create(request).Error
	})
}

func (r *MySQLCourseReviewRepository) UpdatePublishedAndSubmit(ctx context.Context, course *entities.Course, request *entities.CourseReviewRequest) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&entities.Course{}).
			Where("id = ? AND created_by = ? AND status = ?", request.CourseID, request.InstructorID, entities.ContentStatusPublished).
			Select("title", "description", "level", "category_id", "cover_image_url", "access_tier", "price_cents", "currency", "status", "updated_at").Omit(clause.Associations).Updates(course)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("course is unavailable for submission")
		}
		return tx.Create(request).Error
	})
}

func (r *MySQLCourseReviewRepository) ListPending(ctx context.Context) ([]entities.CourseReviewRequest, error) {
	items := make([]entities.CourseReviewRequest, 0)
	err := r.db.WithContext(ctx).Preload("Course").Preload("Course.Author").Preload("Instructor").Where("status = ?", entities.CourseReviewStatusPending).Order("submitted_at ASC").Find(&items).Error
	return items, err
}

func (r *MySQLCourseReviewRepository) Decide(ctx context.Context, id, adminID string, status entities.CourseReviewStatus, notes *string) (*entities.CourseReviewRequest, error) {
	if status == entities.CourseReviewStatusRejected || status == entities.CourseReviewStatusChangesRequested {
		if notes == nil || strings.TrimSpace(*notes) == "" {
			return nil, errors.New("el dictamen de rechazo o pedido de correcciones requiere una nota de feedback pedagógico obligatoria")
		}
	}

	var request entities.CourseReviewRequest
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("(id = ? OR course_id = ?) AND status = ?", id, id, entities.CourseReviewStatusPending).First(&request).Error; err != nil {
			return errors.New("review request is not pending")
		}
		now := time.Now()
		request.Status = status
		request.ReviewerAdminID = &adminID
		request.FeedbackNotes = notes
		request.ReviewedAt = &now

		hasDraft := request.DraftCourseID != nil && *request.DraftCourseID != ""
		if hasDraft {
			if status == entities.CourseReviewStatusApproved {
				if err := publishDraftCloneTx(tx, request.CourseID, *request.DraftCourseID, now); err != nil {
					return err
				}
			} else {
				if err := discardDraftCloneTx(tx, *request.DraftCourseID); err != nil {
					return err
				}
			}
			// The published course itself is the baseline from here on.
			if err := deleteContentSnapshotsTx(tx, request.CourseID); err != nil {
				return err
			}
		} else if status == entities.CourseReviewStatusApproved {
			if err := deleteContentSnapshotsTx(tx, request.CourseID); err != nil {
				return err
			}
		} else {
			// Returning to draft: snapshot the submitted content as baseline
			// so the next submission diffs against it.
			if err := ensureContentSnapshotTx(tx, request.CourseID); err != nil {
				return err
			}
		}

		updates := map[string]any{"status": status, "reviewer_admin_id": adminID, "feedback_notes": notes, "reviewed_at": now}
		if hasDraft {
			updates["draft_course_id"] = nil
		}
		result := tx.Model(&entities.CourseReviewRequest{}).Where("id = ? AND status = ?", request.ID, entities.CourseReviewStatusPending).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("review request is no longer pending")
		}
		courseStatus := entities.ContentStatusDraft
		if status == entities.CourseReviewStatusApproved || hasDraft {
			courseStatus = entities.ContentStatusPublished
		}
		course := tx.Model(&entities.Course{}).Where("id = ?", request.CourseID).Updates(map[string]any{"status": courseStatus, "updated_at": now})
		if course.Error != nil {
			return course.Error
		}
		// With a draft clone, publishing already rewrote the course row with the
		// same status/timestamp, so MySQL may report 0 changed rows. Only the
		// legacy path (status actually transitions) may require exactly 1.
		if !hasDraft && course.RowsAffected != 1 {
			return errors.New("course not found")
		}
		if status == entities.CourseReviewStatusApproved {
			if err := tx.Model(&entities.Lesson{}).
				Where("course_id = ? AND status = ?", request.CourseID, entities.ContentStatusDraft).
				Update("status", entities.ContentStatusPublished).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &request, nil
}

func (r *MySQLCourseReviewRepository) Withdraw(ctx context.Context, idOrCourseID, instructorID string) (*entities.CourseReviewRequest, error) {
	var request entities.CourseReviewRequest
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("(id = ? OR course_id = ?) AND instructor_id = ? AND status IN (?)", idOrCourseID, idOrCourseID, instructorID, []entities.CourseReviewStatus{entities.CourseReviewStatusPending, entities.CourseReviewStatusChangesRequested}).First(&request).Error; err != nil {
			return errors.New("active review request not found for withdrawal")
		}
		now := time.Now()
		request.Status = entities.CourseReviewStatusWithdrawn
		request.ReviewedAt = &now
		withdrawUpdates := map[string]any{"status": entities.CourseReviewStatusWithdrawn, "reviewed_at": now}
		hasDraft := request.DraftCourseID != nil && *request.DraftCourseID != ""
		if hasDraft {
			if err := discardDraftCloneTx(tx, *request.DraftCourseID); err != nil {
				return err
			}
			withdrawUpdates["draft_course_id"] = nil
		}
		res := tx.Model(&entities.CourseReviewRequest{}).Where("id = ?", request.ID).Updates(withdrawUpdates)
		if res.Error != nil {
			return res.Error
		}
		if hasDraft {
			return nil
		}
		courseRes := tx.Model(&entities.Course{}).Where("id = ?", request.CourseID).Updates(map[string]any{"status": entities.ContentStatusDraft, "updated_at": now})
		if courseRes.Error != nil {
			return courseRes.Error
		}
		// Back to draft: snapshot the submitted content as the baseline the
		// next submission will diff against (keeps an existing baseline).
		return ensureContentSnapshotTx(tx, request.CourseID)
	})
	if err != nil {
		return nil, err
	}
	return &request, nil
}

func (r *MySQLCourseReviewRepository) ListByInstructor(ctx context.Context, instructorID string) ([]entities.CourseReviewRequest, error) {
	items := make([]entities.CourseReviewRequest, 0)
	err := r.db.WithContext(ctx).Preload("Course").Where("instructor_id = ?", instructorID).Order("submitted_at DESC").Find(&items).Error
	return items, err
}

// publishDraftCloneTx replaces the published course content with its draft clone
// inside the review decision transaction, preserving original lesson/item IDs
// (and therefore student progress) for matched rows.
func publishDraftCloneTx(tx *gorm.DB, publishedID string, draftID string, now time.Time) error {
	var draft entities.Course
	if err := tx.Preload("Lessons.Items").Where("id = ?", draftID).First(&draft).Error; err != nil {
		return err
	}
	var publishedLessons []entities.Lesson
	if err := tx.Preload("Items").Where("course_id = ?", publishedID).Find(&publishedLessons).Error; err != nil {
		return err
	}
	publishedByID := make(map[string]entities.Lesson, len(publishedLessons))
	for _, lesson := range publishedLessons {
		publishedByID[lesson.ID] = lesson
	}

	matchedOrigins := make(map[string]bool)
	for _, cloneLesson := range draft.Lessons {
		if cloneLesson.OriginLessonID == nil || *cloneLesson.OriginLessonID == "" {
			if err := tx.Model(&entities.Lesson{}).Where("id = ?", cloneLesson.ID).
				Updates(map[string]any{"course_id": publishedID, "updated_at": now}).Error; err != nil {
				return err
			}
			continue
		}
		originID := *cloneLesson.OriginLessonID
		matchedOrigins[originID] = true
		if _, ok := publishedByID[originID]; !ok {
			continue
		}
		if err := tx.Model(&entities.Lesson{}).Where("id = ?", originID).Updates(map[string]any{
			"title": cloneLesson.Title, "description": cloneLesson.Description,
			"estimated_minutes": cloneLesson.EstimatedMinutes, "sort_order": cloneLesson.SortOrder,
			"access_tier": cloneLesson.AccessTier, "category_id": cloneLesson.CategoryID,
			"updated_at": now,
		}).Error; err != nil {
			return err
		}

		origItemOriginSet := make(map[string]bool)
		for _, cloneItem := range cloneLesson.Items {
			if cloneItem.OriginItemID == nil || *cloneItem.OriginItemID == "" {
				if err := tx.Model(&entities.LessonItem{}).Where("id = ?", cloneItem.ID).
					Update("lesson_id", originID).Error; err != nil {
					return err
				}
				continue
			}
			origItemOriginSet[*cloneItem.OriginItemID] = true
			if err := tx.Model(&entities.LessonItem{}).Where("id = ?", *cloneItem.OriginItemID).Updates(map[string]any{
				"content_bank_item_id": cloneItem.ContentBankItemID, "item_type": cloneItem.ItemType,
				"content_text": cloneItem.ContentText, "sort_order": cloneItem.SortOrder,
				"is_required": cloneItem.IsRequired,
			}).Error; err != nil {
				return err
			}
		}
		for _, origItem := range publishedByID[originID].Items {
			if !origItemOriginSet[origItem.ID] {
				if err := tx.Where("id = ?", origItem.ID).Delete(&entities.LessonItem{}).Error; err != nil {
					return err
				}
			}
		}

		// Lesson games: drop the original links, move the clone links over.
		if err := tx.Where("lesson_id = ?", originID).Delete(&entities.LessonGame{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&entities.LessonGame{}).Where("lesson_id = ?", cloneLesson.ID).
			Update("lesson_id", originID).Error; err != nil {
			return err
		}
	}

	var deletedLessonIDs []string
	for _, lesson := range publishedLessons {
		if !matchedOrigins[lesson.ID] {
			deletedLessonIDs = append(deletedLessonIDs, lesson.ID)
		}
	}
	if len(deletedLessonIDs) > 0 {
		if err := tx.Where("lesson_id IN ?", deletedLessonIDs).Delete(&entities.LessonItem{}).Error; err != nil {
			return err
		}
		if err := tx.Where("lesson_id IN ?", deletedLessonIDs).Delete(&entities.LessonGame{}).Error; err != nil {
			return err
		}
		if err := tx.Where("lesson_id IN ?", deletedLessonIDs).Delete(&entities.UserLessonProgress{}).Error; err != nil {
			return err
		}
		if err := tx.Where("lesson_id IN ?", deletedLessonIDs).Delete(&entities.UserLessonGame{}).Error; err != nil {
			return err
		}
		if err := tx.Where("id IN ?", deletedLessonIDs).Delete(&entities.Lesson{}).Error; err != nil {
			return err
		}
	}

	if err := tx.Model(&entities.Course{}).Where("id = ?", publishedID).Updates(map[string]any{
		"title": draft.Title, "description": draft.Description, "level": draft.Level,
		"category_id": draft.CategoryID, "cover_image_url": draft.CoverImageURL,
		"access_tier": draft.AccessTier, "price_cents": draft.PriceCents,
		"currency": draft.Currency, "sort_order": draft.SortOrder, "updated_at": now,
	}).Error; err != nil {
		return err
	}

	return tx.Where("id = ?", draftID).Delete(&entities.Course{}).Error
}

func discardDraftCloneTx(tx *gorm.DB, draftID string) error {
	var lessonIDs []string
	if err := tx.Model(&entities.Lesson{}).Where("course_id = ?", draftID).Pluck("id", &lessonIDs).Error; err != nil {
		return err
	}
	if len(lessonIDs) > 0 {
		if err := tx.Where("lesson_id IN ?", lessonIDs).Delete(&entities.LessonItem{}).Error; err != nil {
			return err
		}
		if err := tx.Where("lesson_id IN ?", lessonIDs).Delete(&entities.LessonGame{}).Error; err != nil {
			return err
		}
	}
	if err := tx.Where("course_id = ?", draftID).Delete(&entities.Lesson{}).Error; err != nil {
		return err
	}
	return tx.Where("id = ?", draftID).Delete(&entities.Course{}).Error
}
