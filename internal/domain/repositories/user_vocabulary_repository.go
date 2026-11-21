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
