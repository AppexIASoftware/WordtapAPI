package vocabulary

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/vocabulary/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/vocabulary/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

type stubUserVocabRepo struct {
	items           []entities.UserVocabulary
	lastLimit       int
	lastUserID      string
	lastItemID      string
	lastKind        string
	lastQuality     int
	lastInsightsOpt domainRepo.ReviewInsightsQueryOptions
	insightsResult  *domainRepo.ReviewInsightsResult
}

func (s *stubUserVocabRepo) GetReviewInsights(_ context.Context, opts domainRepo.ReviewInsightsQueryOptions) (*domainRepo.ReviewInsightsResult, error) {
	s.lastInsightsOpt = opts
	if s.insightsResult != nil {
		return s.insightsResult, nil
	}
	return &domainRepo.ReviewInsightsResult{Items: []domainRepo.ReviewInsightItem{}}, nil
}

func (s *stubUserVocabRepo) ListDueReviews(_ context.Context, userID string, _ time.Time, limit int) ([]entities.UserVocabulary, error) {
	s.lastUserID = userID
	s.lastLimit = limit
	return s.items, nil
}

func (s *stubUserVocabRepo) ApplySM2Review(_ context.Context, userID, itemID, itemKind string, quality int) (*entities.UserVocabulary, error) {
	s.lastUserID = userID
	s.lastItemID = itemID
	s.lastKind = itemKind
	s.lastQuality = quality
	uv := &entities.UserVocabulary{ID: "uv-1", UserID: userID, ContentBankItemID: &itemID, EaseFactor: 2.50}
	uv.ApplySM2(quality)
	return uv, nil
}

func TestSM2Router_ListDueAndRecordAnswer(t *testing.T) {
	repo := &stubUserVocabRepo{
		items: []entities.UserVocabulary{{ID: "uv-1", UserID: "u-1"}},
	}
	router := NewSM2Router(queries.NewListDueReviewsHandler(repo), commands.NewRecordSM2ReviewHandler(repo))

	e := echo.New()
	v1 := e.Group("/api/v1")
	router.RegisterRoutes(v1, func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("user_id", "u-1")
			return next(c)
		}
	})

	// 1. GET /review-due clamps limit > 100
	req := httptest.NewRequest(http.MethodGet, "/api/v1/vocabulary/review-due?limit=500", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || repo.lastLimit != 100 || repo.lastUserID != "u-1" {
		t.Fatalf("unexpected review-due response: code=%d limit=%d user=%s", rec.Code, repo.lastLimit, repo.lastUserID)
	}

	// 2. POST /review-answer rejects quality out of range
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/vocabulary/review-answer", bytes.NewBufferString(`{"item_id":"cb-1","quality":7}`))
	badReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	badRec := httptest.NewRecorder()
	e.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid quality, got %d", badRec.Code)
	}

	// 3. POST /review-answer applies SM-2 and returns updated state
	okReq := httptest.NewRequest(http.MethodPost, "/api/v1/vocabulary/review-answer", bytes.NewBufferString(`{"item_id":"cb-1","quality":5}`))
	okReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	okRec := httptest.NewRecorder()
	e.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", okRec.Code, okRec.Body.String())
	}
	var body entities.UserVocabulary
	if err := json.Unmarshal(okRec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body.RepetitionNumber != 1 || body.IntervalDays != 1 || repo.lastKind != "content_bank" {
		t.Fatalf("unexpected SM-2 state: %+v kind=%s", body, repo.lastKind)
	}
}

func TestSM2Router_GetInsights(t *testing.T) {
	repo := &stubUserVocabRepo{
		insightsResult: &domainRepo.ReviewInsightsResult{
			Summary: domainRepo.ReviewInsightsSummary{DueCount: 2, DifficultCount: 1, MasteredCount: 4, TotalTracked: 7, AccuracyPct: 82},
			Items: []domainRepo.ReviewInsightItem{
				{ItemID: "cb-1", ItemKind: "content_bank", Term: "run out", Translation: "quedarse sin", MasteryState: "reinforce", IsDifficult: true},
			},
		},
	}
	router := NewSM2Router(queries.NewListDueReviewsHandler(repo), commands.NewRecordSM2ReviewHandler(repo)).
		WithInsightsHandler(queries.NewGetReviewInsightsHandler(repo))

	e := echo.New()
	v1 := e.Group("/api/v1")
	router.RegisterRoutes(v1, func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("user_id", "u-1")
			return next(c)
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/vocabulary/review-insights?filter=difficult&course_id=c-1&classroom_id=cls-1&limit=999", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.lastInsightsOpt.Filter != domainRepo.ReviewFilterDifficult ||
		repo.lastInsightsOpt.CourseID != "c-1" ||
		repo.lastInsightsOpt.ClassroomID != "cls-1" ||
		repo.lastInsightsOpt.Limit != 100 {
		t.Fatalf("unexpected normalized options: %+v", repo.lastInsightsOpt)
	}
	var payload struct {
		Summary domainRepo.ReviewInsightsSummary `json:"summary"`
		Items   []domainRepo.ReviewInsightItem `json:"items"`
		Count   int                              `json:"count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if payload.Count != 1 || payload.Summary.DifficultCount != 1 || payload.Items[0].Term != "run out" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}
