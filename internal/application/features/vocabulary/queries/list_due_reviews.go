package queries

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

type ListDueReviewsQuery struct {
	UserID string
	Limit  int
}

type ListDueReviewsHandler struct {
	repo domainRepo.UserVocabularyRepository
}

func NewListDueReviewsHandler(repo domainRepo.UserVocabularyRepository) *ListDueReviewsHandler {
	return &ListDueReviewsHandler{repo: repo}
}

func (h *ListDueReviewsHandler) Handle(ctx context.Context, q ListDueReviewsQuery) ([]entities.UserVocabulary, error) {
	userID := strings.TrimSpace(q.UserID)
	if userID == "" {
		return nil, errors.New("usuario requerido")
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}
	return h.repo.ListDueReviews(ctx, userID, time.Now().UTC(), limit)
}
