package queries

import (
	"context"
	"errors"
	"strings"
	"time"

	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

// GetReviewInsightsQuery filters a learner's tracked vocabulary across due, difficult, or mastered buckets.
type GetReviewInsightsQuery struct {
	UserID      string
	Filter      string
	CourseID    string
	ClassroomID string
	Limit       int
}

// GetReviewInsightsHandler validates options and retrieves student SM-2 insights.
type GetReviewInsightsHandler struct {
	reader domainRepo.ReviewInsightsReader
}

// NewGetReviewInsightsHandler constructs a handler for student SM-2 review insights.
func NewGetReviewInsightsHandler(reader domainRepo.ReviewInsightsReader) *GetReviewInsightsHandler {
	return &GetReviewInsightsHandler{reader: reader}
}

func (h *GetReviewInsightsHandler) Handle(ctx context.Context, q GetReviewInsightsQuery) (*domainRepo.ReviewInsightsResult, error) {
	userID := strings.TrimSpace(q.UserID)
	if userID == "" {
		return nil, errors.New("usuario requerido")
	}

	filter := normalizeReviewFilter(q.Filter)
	limit := q.Limit
	if limit <= 0 {
		limit = 40
	} else if limit > 100 {
		limit = 100
	}

	return h.reader.GetReviewInsights(ctx, domainRepo.ReviewInsightsQueryOptions{
		UserID:      userID,
		Filter:      filter,
		CourseID:    strings.TrimSpace(q.CourseID),
		ClassroomID: strings.TrimSpace(q.ClassroomID),
		Limit:       limit,
		AsOf:        time.Now().UTC(),
	})
}

func normalizeReviewFilter(raw string) domainRepo.ReviewInsightsFilter {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(domainRepo.ReviewFilterDue):
		return domainRepo.ReviewFilterDue
	case string(domainRepo.ReviewFilterDifficult):
		return domainRepo.ReviewFilterDifficult
	case string(domainRepo.ReviewFilterMastered):
		return domainRepo.ReviewFilterMastered
	default:
		return domainRepo.ReviewFilterAll
	}
}
