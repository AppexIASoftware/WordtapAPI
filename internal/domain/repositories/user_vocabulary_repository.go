package repositories

import (
	"context"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

const (
	VocabularyItemKindCatalog     = "vocabulary"
	VocabularyItemKindContentBank = "content_bank"
)

// UserVocabularyRepository manages spaced-repetition (SM-2) state per user.
type UserVocabularyRepository interface {
	ListDueReviews(ctx context.Context, userID string, asOf time.Time, limit int) ([]entities.UserVocabulary, error)
	ApplySM2Review(ctx context.Context, userID, itemID, itemKind string, quality int) (*entities.UserVocabulary, error)
}

// ReviewInsightsFilter selects which bucket of tracked vocabulary items to return.
type ReviewInsightsFilter string

const (
	ReviewFilterDue       ReviewInsightsFilter = "due"
	ReviewFilterDifficult ReviewInsightsFilter = "difficult"
	ReviewFilterMastered  ReviewInsightsFilter = "mastered"
	ReviewFilterAll       ReviewInsightsFilter = "all"
)

// ReviewInsightsQueryOptions scopes personal review insights for a learner.
type ReviewInsightsQueryOptions struct {
	UserID      string
	Filter      ReviewInsightsFilter
	CourseID    string
	ClassroomID string
	Limit       int
	AsOf        time.Time
}

// ReviewInsightsSummary reports aggregate learner SM-2 readiness counts.
type ReviewInsightsSummary struct {
	DueCount       int `json:"due_count"`
	DifficultCount int `json:"difficult_count"`
	PendingCount   int `json:"pending_count"`
	MasteredCount  int `json:"mastered_count"`
	TotalTracked   int `json:"total_tracked"`
	AccuracyPct    int `json:"accuracy_pct"`
}

// ReviewInsightItem represents one learner-facing tracked word or phrase with course context.
type ReviewInsightItem struct {
	ItemID           string     `json:"item_id"`
	ItemKind         string     `json:"item_kind"`
	Term             string     `json:"term"`
	Translation      string     `json:"translation"`
	IPA              string     `json:"ipa,omitempty"`
	Explanation      string     `json:"explanation,omitempty"`
	TimesSeen        int        `json:"times_seen"`
	TimesCorrect     int        `json:"times_correct"`
	FailCount        int        `json:"fail_count"`
	AccuracyPct      int        `json:"accuracy_pct"`
	IsDifficult      bool       `json:"is_difficult"`
	MasteryState     string     `json:"mastery_state"`
	EaseFactor       float64    `json:"ease_factor"`
	IntervalDays     int        `json:"interval_days"`
	RepetitionNumber int        `json:"repetition_number"`
	NextReviewDate   *time.Time `json:"next_review_date,omitempty"`
	CourseID         string     `json:"course_id,omitempty"`
	CourseTitle      string     `json:"course_title,omitempty"`
	LessonID         string     `json:"lesson_id,omitempty"`
	LessonTitle      string     `json:"lesson_title,omitempty"`
}

// ReviewInsightsResult bundles learner SM-2 summary counters and matching vocabulary items.
type ReviewInsightsResult struct {
	Summary ReviewInsightsSummary `json:"summary"`
	Items   []ReviewInsightItem   `json:"items"`
}

// ReviewInsightsReader retrieves student-scoped SM-2 inventory and insights.
type ReviewInsightsReader interface {
	GetReviewInsights(ctx context.Context, opts ReviewInsightsQueryOptions) (*ReviewInsightsResult, error)
}
