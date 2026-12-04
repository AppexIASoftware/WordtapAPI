package repositories

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

var ErrTeacherStudentForbidden = errors.New("este estudiante no pertenece a ninguna de tus aulas")

// MySQLTeacherStudentRepository returns student supervision details scoped to a teacher's classrooms.
type MySQLTeacherStudentRepository struct {
	db          *gorm.DB
	studentRepo domainRepo.AdminStudentRepository
}

// NewMySQLTeacherStudentRepository constructs a MySQLTeacherStudentRepository.
func NewMySQLTeacherStudentRepository(db *gorm.DB, studentRepo domainRepo.AdminStudentRepository) *MySQLTeacherStudentRepository {
	return &MySQLTeacherStudentRepository{
		db:          db,
		studentRepo: studentRepo,
	}
}

// HasStudent returns true when studentID is enrolled in at least one classroom owned by teacherID.
func (r *MySQLTeacherStudentRepository) HasStudent(ctx context.Context, teacherID, studentID string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Table("classroom_enrollments ce").
		Joins("INNER JOIN classrooms c ON c.id = ce.classroom_id").
		Where("ce.student_id = ? AND c.teacher_id = ?", studentID, teacherID).
		Limit(1).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

type teacherBaseStudentDetailReader interface {
	GetTeacherBaseStudentDetail(ctx context.Context, studentID string) (*domainRepo.AdminStudentDetail, error)
}

// GetScopedDetail returns student progress filtered to classrooms and courses belonging to teacherID.
func (r *MySQLTeacherStudentRepository) GetScopedDetail(ctx context.Context, teacherID, studentID string) (*domainRepo.AdminStudentDetail, error) {
	enrolled, err := r.HasStudent(ctx, teacherID, studentID)
	if err != nil {
		return nil, err
	}
	if !enrolled {
		return nil, ErrTeacherStudentForbidden
	}

	var detail *domainRepo.AdminStudentDetail
	if baseReader, ok := r.studentRepo.(teacherBaseStudentDetailReader); ok {
		detail, err = baseReader.GetTeacherBaseStudentDetail(ctx, studentID)
	} else {
		detail, err = r.studentRepo.GetStudentDetail(ctx, studentID)
	}
	if err != nil {
		return nil, err
	}

	var ownClassrooms []domainRepo.AdminStudentClassroom
	_ = r.db.WithContext(ctx).
		Table("classroom_enrollments ce").
		Select("c.id as classroom_id, c.name as classroom_name, COALESCE(u.name, '') as teacher_name").
		Joins("INNER JOIN classrooms c ON c.id = ce.classroom_id").
		Joins("LEFT JOIN users u ON u.id = c.teacher_id").
		Where("ce.student_id = ? AND c.teacher_id = ?", studentID, teacherID).
		Scan(&ownClassrooms)
	if ownClassrooms != nil {
		detail.Classrooms = ownClassrooms
	} else {
		detail.Classrooms = []domainRepo.AdminStudentClassroom{}
	}

	courseIDList, allowedCourses := r.teacherCourseIDs(ctx, teacherID, studentID)

	scopedCourses := make([]domainRepo.AdminStudentCourseProgress, 0, len(detail.Courses))
	for _, c := range detail.Courses {
		if _, ok := allowedCourses[c.CourseID]; ok {
			scopedCourses = append(scopedCourses, c)
		}
	}
	detail.Courses = scopedCourses
	detail.PushDevicesCount = 0
	detail.NotificationsSentCount = 0

	if err := r.populateScopedSM2Summary(ctx, detail, studentID, courseIDList); err != nil {
		return nil, err
	}
	return detail, nil
}

// TeacherCourseOption represents a course owned by or assigned to a teacher for filtering.
type TeacherCourseOption struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// ListScopedVocabulary lists student vocabulary restricted to courses owned or taught by teacherID.
func (r *MySQLTeacherStudentRepository) ListScopedVocabulary(
	ctx context.Context,
	teacherID, studentID, courseID string,
	filter domainRepo.VocabularyFilterType,
	search string,
	limit, offset int,
) ([]domainRepo.AdminStudentVocabularyItem, int64, []TeacherCourseOption, error) {
	courseIDs, allowed := r.teacherCourseIDs(ctx, teacherID, studentID)
	if len(courseIDs) == 0 {
		return []domainRepo.AdminStudentVocabularyItem{}, 0, []TeacherCourseOption{}, nil
	}

	var courseOpts []TeacherCourseOption
	_ = r.db.WithContext(ctx).Table("courses").
		Select("id, title").
		Where("id IN ? AND status = ?", courseIDs, entities.ContentStatusPublished).
		Order("title ASC").
		Scan(&courseOpts).Error
	if courseOpts == nil {
		courseOpts = []TeacherCourseOption{}
	}

	targetCourseIDs := courseIDs
	if cleanCourseID := strings.TrimSpace(courseID); cleanCourseID != "" {
		if _, ok := allowed[cleanCourseID]; !ok {
			return []domainRepo.AdminStudentVocabularyItem{}, 0, courseOpts, nil
		}
		targetCourseIDs = []string{cleanCourseID}
	}

	items, total, err := queryStudentVocabulary(ctx, r.db, studentID, filter, search, limit, offset, scopeVocabToCourses(targetCourseIDs))
	return items, total, courseOpts, err
}

func (r *MySQLTeacherStudentRepository) teacherCourseIDs(ctx context.Context, teacherID, studentID string) ([]string, map[string]struct{}) {
	var classrooms []entities.Classroom
	_ = r.db.WithContext(ctx).
		Table("classrooms c").
		Select("c.id, c.course_id, c.assigned_courses").
		Joins("INNER JOIN classroom_enrollments ce ON ce.classroom_id = c.id").
		Where("ce.student_id = ? AND c.teacher_id = ?", studentID, teacherID).
		Find(&classrooms).Error

	allowed := make(map[string]struct{})
	out := make([]string, 0)
	for _, cls := range classrooms {
		for _, id := range assignedCourseIDs(cls) {
			if _, exists := allowed[id]; exists || id == "" {
				continue
			}
			allowed[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out, allowed
}

func scopeVocabToCourses(courseIDs []string) func(*gorm.DB) *gorm.DB {
	return func(q *gorm.DB) *gorm.DB {
		return q.Where(`EXISTS (
			SELECT 1
			FROM lesson_items li
			INNER JOIN lessons l ON l.id = li.lesson_id
			INNER JOIN courses c ON c.id = l.course_id
			WHERE l.course_id IN ?
			AND c.status = ?
			AND l.status = ?
			AND (
				(uv.content_bank_item_id IS NOT NULL AND uv.content_bank_item_id <> '' AND li.content_bank_item_id = uv.content_bank_item_id)
				OR (uv.vocabulary_item_id IS NOT NULL AND uv.vocabulary_item_id <> '' AND li.vocabulary_item_id = uv.vocabulary_item_id)
			)
		)`, courseIDs, entities.ContentStatusPublished, entities.ContentStatusPublished)
	}
}

func (r *MySQLTeacherStudentRepository) populateScopedSM2Summary(
	ctx context.Context,
	detail *domainRepo.AdminStudentDetail,
	studentID string,
	courseIDs []string,
) error {
	detail.SM2Summary = domainRepo.AdminStudentSM2Summary{
		WeakTerms: []domainRepo.AdminStudentWeakTerm{},
	}
	if len(courseIDs) == 0 {
		return nil
	}

	var sm2Agg struct {
		TotalTracked  int `gorm:"column:total_tracked"`
		DueCount      int `gorm:"column:due_count"`
		MasteredCount int `gorm:"column:mastered_count"`
		TotalSeen     int `gorm:"column:total_seen"`
		TotalCorrect  int `gorm:"column:total_correct"`
	}
	scope := scopeVocabToCourses(courseIDs)
	if err := scope(r.db.WithContext(ctx).Table("user_vocabularies uv")).
		Select(`COUNT(*) AS total_tracked,
			COALESCE(SUM(CASE WHEN uv.next_review_date IS NULL OR uv.next_review_date <= CURRENT_TIMESTAMP THEN 1 ELSE 0 END), 0) AS due_count,
			COALESCE(SUM(CASE WHEN uv.repetition_number >= 3 AND uv.interval_days >= 7 THEN 1 ELSE 0 END), 0) AS mastered_count,
			COALESCE(SUM(uv.times_seen), 0) AS total_seen,
			COALESCE(SUM(uv.times_correct), 0) AS total_correct`).
		Where("uv.user_id = ? AND uv.times_seen > 0", studentID).
		Scan(&sm2Agg).Error; err != nil {
		return err
	}
	detail.SM2Summary.TotalTracked = sm2Agg.TotalTracked
	detail.SM2Summary.DueCount = sm2Agg.DueCount
	detail.SM2Summary.MasteredCount = sm2Agg.MasteredCount
	detail.SM2Summary.AccuracyPercent = roundedPercent(sm2Agg.TotalCorrect, sm2Agg.TotalSeen)

	var weakTerms []domainRepo.AdminStudentWeakTerm
	if err := scope(r.db.WithContext(ctx).Table("user_vocabularies uv")).
		Joins("LEFT JOIN content_bank_items cbi ON cbi.id = uv.content_bank_item_id").
		Joins("LEFT JOIN vocabulary_items vi ON vi.id = uv.vocabulary_item_id").
		Select(`COALESCE(NULLIF(uv.content_bank_item_id, ''), NULLIF(uv.vocabulary_item_id, ''), '') AS item_id,
			CASE WHEN uv.content_bank_item_id IS NOT NULL AND uv.content_bank_item_id <> '' THEN 'content_bank' ELSE 'vocabulary' END AS item_kind,
			COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') AS term,
			COALESCE(NULLIF(cbi.prompt_text, ''), NULLIF(vi.spanish, ''), '') AS translation,
			uv.times_seen, uv.times_correct, uv.ease_factor, uv.interval_days, uv.repetition_number, uv.is_difficult, uv.next_review_date, uv.last_reviewed_at`).
		Where("uv.user_id = ? AND uv.times_seen > 0 AND (uv.is_difficult = ? OR uv.ease_factor < ?) AND COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') <> ''", studentID, true, 2.3).
		Order("(uv.times_seen - uv.times_correct) DESC, uv.ease_factor ASC, uv.times_seen DESC").
		Limit(6).
		Scan(&weakTerms).Error; err != nil {
		return err
	}
	for i := range weakTerms {
		weakTerms[i].FailRatePercent = roundedPercent(weakTerms[i].TimesSeen-weakTerms[i].TimesCorrect, weakTerms[i].TimesSeen)
	}
	if weakTerms != nil {
		detail.SM2Summary.WeakTerms = weakTerms
	}
	return nil
}
