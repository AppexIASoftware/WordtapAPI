package repositories

import (
	"context"
	"time"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// GetTutorLearnerContext gathers active course, recent completed lessons, and difficult vocabulary for Tutor personalization.
func (r *MySQLUserRepository) GetTutorLearnerContext(ctx context.Context, userID string) (*commands.LearnerContext, error) {
	if r == nil || r.db == nil || userID == "" {
		return nil, nil
	}

	out := &commands.LearnerContext{}

	var lessonRows []struct {
		LessonTitle string     `gorm:"column:lesson_title"`
		CourseTitle string     `gorm:"column:course_title"`
		CompletedAt *time.Time `gorm:"column:completed_at"`
		ProgressPct float64    `gorm:"column:progress_percent"`
	}
	err := r.db.WithContext(ctx).
		Table("user_lesson_progresses ulp").
		Select("l.title AS lesson_title, c.title AS course_title, ulp.completed_at, ulp.progress_percent").
		Joins("INNER JOIN lessons l ON l.id = ulp.lesson_id").
		Joins("INNER JOIN courses c ON c.id = l.course_id").
		Where("ulp.user_id = ? AND c.status = ? AND l.status = ?", userID, entities.ContentStatusPublished, entities.ContentStatusPublished).
		Order("ulp.updated_at DESC").
		Limit(6).
		Scan(&lessonRows).Error
	if err != nil {
		return nil, err
	}
	for i, row := range lessonRows {
		if i == 0 && row.CourseTitle != "" {
			out.ActiveCourse = row.CourseTitle
		}
		if (row.CompletedAt != nil || row.ProgressPct >= 100.0) && row.LessonTitle != "" {
			out.RecentLessons = append(out.RecentLessons, row.LessonTitle)
		}
	}

	var difficult []string
	err = r.db.WithContext(ctx).
		Table("user_vocabularies uv").
		Select("cbi.target_text").
		Joins("INNER JOIN content_bank_items cbi ON cbi.id = uv.content_bank_item_id").
		Where("uv.user_id = ? AND uv.times_seen > 0 AND (uv.is_difficult = 1 OR uv.ease_factor < 2.3) AND NOT (uv.repetition_number >= 3 AND uv.interval_days >= 7) AND COALESCE(NULLIF(cbi.target_text, ''), '') <> ''", userID).
		Order("uv.is_difficult DESC, uv.ease_factor ASC, uv.times_seen DESC").
		Limit(5).
		Pluck("cbi.target_text", &difficult).Error
	if err != nil {
		return nil, err
	}
	out.DifficultWords = difficult

	return out, nil
}
