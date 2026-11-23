package repositories

import (
	"context"
	"errors"
	"time"
)

// ErrStudentNotFound indicates the requested student does not exist.
var ErrStudentNotFound = errors.New("student not found")

// AdminStudentCourseProgress summarizes a student's progress within a single course.
type AdminStudentCourseProgress struct {
	CourseID         string     `json:"course_id"`
	CourseTitle      string     `json:"course_title"`
	CompletedLessons int        `json:"completed_lessons"`
	TotalLessons     int        `json:"total_lessons"`
	ProgressPercent  int        `json:"progress_percent"`
	LastActivityAt   *time.Time `json:"last_activity_at,omitempty"`
}

// AdminStudentClassroom summarizes a student's enrollment in a classroom.
type AdminStudentClassroom struct {
	ClassroomID   string    `json:"classroom_id"`
	ClassroomName string    `json:"classroom_name"`
	TeacherName   string    `json:"teacher_name"`
	EnrolledAt    time.Time `json:"enrolled_at"`
}

// AdminStudentWeakTerm summarizes a vocabulary or content item where the student struggles.
type AdminStudentWeakTerm struct {
	ItemID           string     `json:"item_id"`
	ItemKind         string     `json:"item_kind"`
	Term             string     `json:"term"`
	Translation      string     `json:"translation"`
	TimesSeen        int        `json:"times_seen"`
	TimesCorrect     int        `json:"times_correct"`
	FailRatePercent  int        `json:"fail_rate_percent"`
	EaseFactor       float64    `json:"ease_factor"`
	IntervalDays     int        `json:"interval_days"`
	RepetitionNumber int        `json:"repetition_number"`
	IsDifficult      bool       `json:"is_difficult"`
	NextReviewDate   *time.Time `json:"next_review_date,omitempty"`
	LastReviewedAt   *time.Time `json:"last_reviewed_at,omitempty"`
}

// AdminStudentSM2Summary aggregates spaced-repetition metrics for a student.
type AdminStudentSM2Summary struct {
	TotalTracked    int                    `json:"total_tracked"`
	DueCount        int                    `json:"due_count"`
	MasteredCount   int                    `json:"mastered_count"`
	AccuracyPercent int                    `json:"accuracy_percent"`
	WeakTerms       []AdminStudentWeakTerm `json:"weak_terms"`
}

// AdminStudentDetail holds full supervision details for a single student.
type AdminStudentDetail struct {
	ID                     string                       `json:"id"`
	Name                   string                       `json:"name"`
	Email                  string                       `json:"email"`
	LearningLevel          string                       `json:"learning_level"`
	AccessTier             string                       `json:"access_tier"`
	IsActive               bool                         `json:"is_active"`
	CreatedAt              time.Time                    `json:"created_at"`
	CurrentStreakDays      int                          `json:"current_streak_days"`
	LongestStreakDays      int                          `json:"longest_streak_days"`
	TotalPoints            int                          `json:"total_points"`
	TotalStars             int                          `json:"total_stars"`
	LivesRemaining         int                          `json:"lives_remaining"`
	LessonsCompleted       int                          `json:"lessons_completed"`
	GamesCompleted         int                          `json:"games_completed"`
	WordsLearned           int                          `json:"words_learned"`
	AccuracyPercent        float64                      `json:"accuracy_percent"`
	PushDevicesCount       int                          `json:"push_devices_count"`
	NotificationsSentCount int                          `json:"notifications_sent_count"`
	LastActivityDate       *time.Time                   `json:"last_activity_date,omitempty"`
	Courses                []AdminStudentCourseProgress `json:"courses"`
	Classrooms             []AdminStudentClassroom      `json:"classrooms"`
	SM2Summary             AdminStudentSM2Summary       `json:"sm2_summary"`
}

// AdminStudentStatusResult is returned after toggling a student's active status.
type AdminStudentStatusResult struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	IsActive bool   `json:"is_active"`
}

// AdminStudentRepository abstracts admin supervision queries and mutations on students.
type AdminStudentRepository interface {
	GetStudentDetail(ctx context.Context, studentID string) (*AdminStudentDetail, error)
	UpdateStudentStatus(ctx context.Context, studentID string, isActive bool) (*AdminStudentStatusResult, error)
}
