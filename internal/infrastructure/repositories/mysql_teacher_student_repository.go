package repositories

import (
	"context"
	"errors"

	"gorm.io/gorm"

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

// GetScopedDetail returns student progress filtered to classrooms and courses belonging to teacherID.
func (r *MySQLTeacherStudentRepository) GetScopedDetail(ctx context.Context, teacherID, studentID string) (*domainRepo.AdminStudentDetail, error) {
	enrolled, err := r.HasStudent(ctx, teacherID, studentID)
	if err != nil {
		return nil, err
	}
	if !enrolled {
		return nil, ErrTeacherStudentForbidden
	}

	detail, err := r.studentRepo.GetStudentDetail(ctx, studentID)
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

	var ownCourseIDs []string
	_ = r.db.WithContext(ctx).Table("courses").
		Where("created_by = ?", teacherID).
		Pluck("id", &ownCourseIDs).Error
	var assignedCourseIDs []string
	_ = r.db.WithContext(ctx).Table("classrooms").
		Where("teacher_id = ? AND course_id IS NOT NULL AND course_id <> ''", teacherID).
		Pluck("course_id", &assignedCourseIDs).Error

	allowedCourses := make(map[string]struct{}, len(ownCourseIDs)+len(assignedCourseIDs))
	for _, id := range ownCourseIDs {
		allowedCourses[id] = struct{}{}
	}
	for _, id := range assignedCourseIDs {
		allowedCourses[id] = struct{}{}
	}

	scopedCourses := make([]domainRepo.AdminStudentCourseProgress, 0, len(detail.Courses))
	for _, c := range detail.Courses {
		if _, ok := allowedCourses[c.CourseID]; ok {
			scopedCourses = append(scopedCourses, c)
		}
	}
	detail.Courses = scopedCourses
	detail.PushDevicesCount = 0
	detail.NotificationsSentCount = 0

	return detail, nil
}
