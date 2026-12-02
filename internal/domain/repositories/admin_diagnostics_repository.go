package repositories

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// StudentVocabularyQuery carries normalized pagination and filter inputs for student vocabulary lists.
type StudentVocabularyQuery struct {
	Filter VocabularyFilterType
	Search string
	Limit  int
	Offset int
}

// ParseStudentVocabularyQuery normalizes query string parameters with bounded limits.
func ParseStudentVocabularyQuery(filterRaw, searchRaw, limitRaw, offsetRaw string) StudentVocabularyQuery {
	filter := VocabularyFilterType(strings.ToLower(strings.TrimSpace(filterRaw)))
	if filter == "" {
		filter = VocabularyFilterAll
	}
	limit, _ := strconv.Atoi(limitRaw)
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	offset, _ := strconv.Atoi(offsetRaw)
	if offset < 0 {
		offset = 0
	}
	return StudentVocabularyQuery{
		Filter: filter,
		Search: strings.TrimSpace(searchRaw),
		Limit:  limit,
		Offset: offset,
	}
}

// VocabularyFilterType enumerates supported filters for student SM-2 vocabulary inspection.
type VocabularyFilterType string

const (
	VocabularyFilterAll       VocabularyFilterType = "all"
	VocabularyFilterDue       VocabularyFilterType = "due"
	VocabularyFilterDifficult VocabularyFilterType = "difficult"
	VocabularyFilterMastered  VocabularyFilterType = "mastered"
)

// AdminStudentVocabularyItem represents a paginated SM-2 tracked term for a student.
type AdminStudentVocabularyItem struct {
	ID               string     `json:"id"`
	ItemID           string     `json:"item_id"`
	ItemKind         string     `json:"item_kind"`
	Term             string     `json:"term"`
	Translation      string     `json:"translation"`
	Status           string     `json:"status"`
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

// AdminGlobalCriticalTerm represents a high-failure term across the platform.
type AdminGlobalCriticalTerm struct {
	ItemID           string  `json:"item_id"`
	ItemKind         string  `json:"item_kind"`
	Term             string  `json:"term"`
	Translation      string  `json:"translation"`
	AffectedStudents int     `json:"affected_students"`
	TotalAttempts    int     `json:"total_attempts"`
	FailRatePercent  int     `json:"fail_rate_percent"`
	AvgEaseFactor    float64 `json:"avg_ease_factor"`
	CourseID         string  `json:"course_id,omitempty"`
	CourseTitle      string  `json:"course_title,omitempty"`
}

// GlobalStumbleCourseOption represents a published course available to filter global stumbles.
type GlobalStumbleCourseOption struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// GlobalStumbleTargetCounts reports estimated recipients for global reinforcement filters.
type GlobalStumbleTargetCounts struct {
	All        int `json:"all"`
	Struggling int `json:"struggling"`
}

// GlobalStumblesFilter configures filtering for platform-wide SM-2 stumble terms.
type GlobalStumblesFilter struct {
	CourseID    string
	Level       string
	Search      string
	MinFailRate int
	Limit       int
}

// GlobalStumblesResult bundles filtered critical terms with course options, policy, and audience estimates.
type GlobalStumblesResult struct {
	Terms        []AdminGlobalCriticalTerm   `json:"terms"`
	Courses      []GlobalStumbleCourseOption `json:"courses"`
	Policy       *entities.SM2Policy         `json:"policy,omitempty"`
	TargetCounts GlobalStumbleTargetCounts   `json:"target_counts"`
	Threshold    int                         `json:"threshold"`
}

// AdminAtRiskStudent highlights students with accumulated due reviews or low accuracy.
type AdminAtRiskStudent struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Email            string     `json:"email"`
	LearningLevel    string     `json:"learning_level"`
	DueCount         int        `json:"due_count"`
	TotalAttempts    int        `json:"total_attempts"`
	AccuracyPercent  int        `json:"accuracy_percent"`
	LastActivityDate *time.Time `json:"last_activity_date,omitempty"`
}

// AdminGlobalDiagnostics aggregates platform-wide SM-2 telemetry, critical terms, and courses for Admin/Moderator views.
type AdminGlobalDiagnostics struct {
	StudentsTracked     int                         `json:"students_tracked"`
	TotalVocabRecords   int                         `json:"total_vocab_records"`
	TotalDueReviews     int                         `json:"total_due_reviews"`
	AvgAccuracyPercent  int                         `json:"avg_accuracy_percent"`
	AtRiskStudentsCount int                         `json:"at_risk_students_count"`
	CriticalThreshold   int                         `json:"critical_threshold"`
	Courses             []GlobalStumbleCourseOption `json:"courses"`
	CriticalTerms       []AdminGlobalCriticalTerm   `json:"critical_terms"`
	AtRiskStudents      []AdminAtRiskStudent        `json:"at_risk_students"`
}

// AdminDiagnosticsRepository queries student vocabulary detail and global SM-2 diagnostics.
type AdminDiagnosticsRepository interface {
	ListStudentVocabulary(ctx context.Context, studentID string, filter VocabularyFilterType, search string, limit, offset int) ([]AdminStudentVocabularyItem, int64, error)
	GetGlobalDiagnostics(ctx context.Context, criticalThreshold int) (*AdminGlobalDiagnostics, error)
}
