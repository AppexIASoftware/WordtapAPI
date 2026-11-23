package repositories

import "context"

// TeacherStudentRepository enforces classroom-scoped student access for instructors.
type TeacherStudentRepository interface {
	HasStudent(ctx context.Context, teacherID, studentID string) (bool, error)
	GetScopedDetail(ctx context.Context, teacherID, studentID string) (*AdminStudentDetail, error)
}
