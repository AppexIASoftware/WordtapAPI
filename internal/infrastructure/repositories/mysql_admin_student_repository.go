package repositories

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

// MySQLAdminStudentRepository implements AdminStudentRepository using GORM/MySQL.
type MySQLAdminStudentRepository struct {
	db *gorm.DB
}

// NewMySQLAdminStudentRepository creates a MySQLAdminStudentRepository.
func NewMySQLAdminStudentRepository(db *gorm.DB) *MySQLAdminStudentRepository {
	return &MySQLAdminStudentRepository{db: db}
}

// GetStudentDetail returns profile, learning stats, and platform-published course/SM-2 progress (no teacher classroom data).
func (r *MySQLAdminStudentRepository) GetStudentDetail(ctx context.Context, studentID string) (*domainRepo.AdminStudentDetail, error) {
	return r.getStudentDetailWithScope(ctx, studentID, true)
}

// GetTeacherBaseStudentDetail returns base student profile and published courses across authors
// so MySQLTeacherStudentRepository can scope them strictly to that teacher's classrooms.
func (r *MySQLAdminStudentRepository) GetTeacherBaseStudentDetail(ctx context.Context, studentID string) (*domainRepo.AdminStudentDetail, error) {
	return r.getStudentDetailWithScope(ctx, studentID, false)
}

func (r *MySQLAdminStudentRepository) getStudentDetailWithScope(ctx context.Context, studentID string, platformOnly bool) (*domainRepo.AdminStudentDetail, error) {
	var student entities.User
	err := r.db.WithContext(ctx).
		Preload("LearningStats").
		Where("id = ? AND role = ?", studentID, entities.RoleStudent).
		First(&student).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domainRepo.ErrStudentNotFound
		}
		return nil, err
	}

	detail := &domainRepo.AdminStudentDetail{
		ID:            student.ID,
		Name:          student.Name,
		Email:         student.Email,
		LearningLevel: student.LearningLevel,
		AccessTier:    string(student.AccessTier),
		IsActive:      student.IsActive,
		CreatedAt:     student.CreatedAt,
		Courses:       []domainRepo.AdminStudentCourseProgress{},
		Classrooms:    []domainRepo.AdminStudentClassroom{},
		SM2Summary: domainRepo.AdminStudentSM2Summary{
			WeakTerms: []domainRepo.AdminStudentWeakTerm{},
		},
	}

	if student.LearningStats != nil {
		detail.CurrentStreakDays = student.LearningStats.CurrentStreakDays
		detail.LongestStreakDays = student.LearningStats.LongestStreakDays
		detail.TotalPoints = student.LearningStats.TotalPoints
		detail.TotalStars = student.LearningStats.TotalStars
		detail.LivesRemaining = student.LearningStats.LivesRemaining
		detail.LessonsCompleted = student.LearningStats.LessonsCompleted
		detail.GamesCompleted = student.LearningStats.GamesCompleted
		detail.WordsLearned = student.LearningStats.WordsLearned
		detail.AccuracyPercent = student.LearningStats.AccuracyPercent
		detail.LastActivityDate = student.LearningStats.LastActivityDate
	}

	var devicesCount int64
	_ = r.db.WithContext(ctx).Table("user_devices").
		Where("user_id = ? AND is_active = ?", studentID, true).
		Count(&devicesCount).Error
	detail.PushDevicesCount = int(devicesCount)

	var notifCount int64
	_ = r.db.WithContext(ctx).Table("notifications").
		Where("user_id = ?", studentID).
		Count(&notifCount).Error
	detail.NotificationsSentCount = int(notifCount)

	var courseRows []struct {
		CourseID         string
		CourseTitle      string
		CompletedLessons int
		LastActivityAt   *time.Time
	}
	courseQuery := r.db.WithContext(ctx).
		Table("user_lesson_progresses ulp").
		Select("c.id as course_id, c.title as course_title, COUNT(DISTINCT ulp.lesson_id) as completed_lessons, MAX(ulp.updated_at) as last_activity_at").
		Joins("INNER JOIN lessons l ON l.id = ulp.lesson_id").
		Joins("INNER JOIN courses c ON c.id = l.course_id").
		Where("ulp.user_id = ? AND c.status = ? AND l.status = ?", studentID, entities.ContentStatusPublished, entities.ContentStatusPublished)
	if platformOnly {
		courseQuery = courseQuery.Where("c.owner_type = ?", entities.OwnerTypePlatform)
	}
	courseQuery.
		Group("c.id, c.title").
		Order("last_activity_at DESC").
		Scan(&courseRows)

	if len(courseRows) > 0 {
		courseIDs := make([]string, 0, len(courseRows))
		for _, cr := range courseRows {
			courseIDs = append(courseIDs, cr.CourseID)
		}
		totalByCourse := make(map[string]int)
		var totals []struct {
			CourseID string
			Total    int
		}
		r.db.WithContext(ctx).
			Table("lessons").
			Select("course_id, COUNT(*) as total").
			Where("course_id IN ? AND status = ?", courseIDs, entities.ContentStatusPublished).
			Group("course_id").
			Scan(&totals)
		for _, t := range totals {
			totalByCourse[t.CourseID] = t.Total
		}

		for _, cr := range courseRows {
			total := totalByCourse[cr.CourseID]
			pct := 0
			if total > 0 {
				pct = (cr.CompletedLessons * 100) / total
				if pct > 100 {
					pct = 100
				}
			}
			detail.Courses = append(detail.Courses, domainRepo.AdminStudentCourseProgress{
				CourseID:         cr.CourseID,
				CourseTitle:      cr.CourseTitle,
				CompletedLessons: cr.CompletedLessons,
				TotalLessons:     total,
				ProgressPercent:  pct,
				LastActivityAt:   cr.LastActivityAt,
			})
		}
	}

	var sm2Agg struct {
		TotalTracked  int `gorm:"column:total_tracked"`
		DueCount      int `gorm:"column:due_count"`
		MasteredCount int `gorm:"column:mastered_count"`
		TotalSeen     int `gorm:"column:total_seen"`
		TotalCorrect  int `gorm:"column:total_correct"`
	}

	if platformOnly {
		platformIDs := loadPublishedPlatformCourseIDs(ctx, r.db)
		if len(platformIDs) == 0 {
			return detail, nil
		}
		if err := scopeVocabToCourses(platformIDs)(r.db.WithContext(ctx).Table("user_vocabularies uv")).
			Select(`COUNT(*) AS total_tracked,
				COALESCE(SUM(CASE WHEN uv.next_review_date IS NULL OR uv.next_review_date <= CURRENT_TIMESTAMP THEN 1 ELSE 0 END), 0) AS due_count,
				COALESCE(SUM(CASE WHEN uv.repetition_number >= 3 AND uv.interval_days >= 7 THEN 1 ELSE 0 END), 0) AS mastered_count,
				COALESCE(SUM(uv.times_seen), 0) AS total_seen,
				COALESCE(SUM(uv.times_correct), 0) AS total_correct`).
			Where("uv.user_id = ?", studentID).
			Scan(&sm2Agg).Error; err != nil {
			return nil, err
		}
		detail.SM2Summary.TotalTracked = sm2Agg.TotalTracked
		detail.SM2Summary.DueCount = sm2Agg.DueCount
		detail.SM2Summary.MasteredCount = sm2Agg.MasteredCount
		detail.SM2Summary.AccuracyPercent = roundedPercent(sm2Agg.TotalCorrect, sm2Agg.TotalSeen)

		var weakTerms []domainRepo.AdminStudentWeakTerm
		if err := scopeVocabToCourses(platformIDs)(r.db.WithContext(ctx).Table("user_vocabularies uv")).
			Joins("LEFT JOIN content_bank_items cbi ON cbi.id = uv.content_bank_item_id").
			Joins("LEFT JOIN vocabulary_items vi ON vi.id = uv.vocabulary_item_id").
			Select(`COALESCE(NULLIF(uv.content_bank_item_id, ''), NULLIF(uv.vocabulary_item_id, ''), '') AS item_id,
				CASE WHEN uv.content_bank_item_id IS NOT NULL AND uv.content_bank_item_id <> '' THEN 'content_bank' ELSE 'vocabulary' END AS item_kind,
				COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') AS term,
				COALESCE(NULLIF(cbi.prompt_text, ''), NULLIF(vi.spanish, ''), '') AS translation,
				uv.times_seen,
				uv.times_correct,
				uv.ease_factor,
				uv.interval_days,
				uv.repetition_number,
				uv.is_difficult,
				uv.next_review_date,
				uv.last_reviewed_at`).
			Where("uv.user_id = ? AND uv.times_seen > 0 AND (uv.is_difficult = ? OR uv.ease_factor < ?) AND COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') <> ''", studentID, true, 2.3).
			Order("(uv.times_seen - uv.times_correct) DESC, uv.ease_factor ASC, uv.times_seen DESC").
			Limit(6).
			Scan(&weakTerms).Error; err != nil {
			return nil, err
		}
		for i := range weakTerms {
			weakTerms[i].FailRatePercent = roundedPercent(
				weakTerms[i].TimesSeen-weakTerms[i].TimesCorrect,
				weakTerms[i].TimesSeen,
			)
		}
		if weakTerms != nil {
			detail.SM2Summary.WeakTerms = weakTerms
		}
		return detail, nil
	}

	if err := r.db.WithContext(ctx).
		Table("user_vocabularies").
		Select(`COUNT(*) AS total_tracked,
			COALESCE(SUM(CASE WHEN next_review_date IS NULL OR next_review_date <= CURRENT_TIMESTAMP THEN 1 ELSE 0 END), 0) AS due_count,
			COALESCE(SUM(CASE WHEN repetition_number >= 3 AND interval_days >= 7 THEN 1 ELSE 0 END), 0) AS mastered_count,
			COALESCE(SUM(times_seen), 0) AS total_seen,
			COALESCE(SUM(times_correct), 0) AS total_correct`).
		Where("user_id = ?", studentID).
		Scan(&sm2Agg).Error; err != nil {
		return nil, err
	}
	detail.SM2Summary.TotalTracked = sm2Agg.TotalTracked
	detail.SM2Summary.DueCount = sm2Agg.DueCount
	detail.SM2Summary.MasteredCount = sm2Agg.MasteredCount
	detail.SM2Summary.AccuracyPercent = roundedPercent(sm2Agg.TotalCorrect, sm2Agg.TotalSeen)

	return detail, nil
}

// UpdateStudentStatus toggles a student's active status and revokes sessions when suspended.
func (r *MySQLAdminStudentRepository) UpdateStudentStatus(ctx context.Context, studentID string, isActive bool) (*domainRepo.AdminStudentStatusResult, error) {
	var student entities.User
	err := r.db.WithContext(ctx).
		Where("id = ? AND role = ?", studentID, entities.RoleStudent).
		First(&student).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domainRepo.ErrStudentNotFound
		}
		return nil, err
	}

	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&entities.User{}).
			Where("id = ? AND role = ?", studentID, entities.RoleStudent).
			Update("is_active", isActive).Error; err != nil {
			return err
		}
		if !isActive {
			if err := tx.Where("user_id = ?", studentID).Delete(&entities.UserSession{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &domainRepo.AdminStudentStatusResult{
		ID:       student.ID,
		Name:     student.Name,
		Email:    student.Email,
		IsActive: isActive,
	}, nil
}
