package repositories

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

// MySQLReinforceStore schedules SM-2 reinforcement terms in user_vocabularies.
type MySQLReinforceStore struct {
	db *gorm.DB
}

// NewMySQLReinforceStore constructs a MySQLReinforceStore.
func NewMySQLReinforceStore(db *gorm.DB) *MySQLReinforceStore {
	return &MySQLReinforceStore{db: db}
}

type resolvedTermRef struct {
	ItemID   string
	ItemKind string
}

// ScheduleTermsForStudents resolves target terms and sets next_review_date = nowUTC and is_difficult = true.
func (s *MySQLReinforceStore) ScheduleTermsForStudents(
	ctx context.Context,
	studentIDs []string,
	terms []notificationdispatch.ReinforceTermInput,
	nowUTC time.Time,
) (int, error) {
	resolved := make([]resolvedTermRef, 0, len(terms))
	seenKeys := make(map[string]struct{}, len(terms))

	for _, t := range terms {
		ref, ok := s.resolveTerm(ctx, t)
		if !ok {
			continue
		}
		key := ref.ItemKind + ":" + ref.ItemID
		if _, exists := seenKeys[key]; exists {
			continue
		}
		seenKeys[key] = struct{}{}
		resolved = append(resolved, ref)
	}

	if len(resolved) == 0 {
		return 0, nil
	}

	scheduled := 0
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, sid := range studentIDs {
			for _, ref := range resolved {
				col := "content_bank_item_id"
				if ref.ItemKind == domainRepo.VocabularyItemKindCatalog {
					col = "vocabulary_item_id"
				}
				var uv entities.UserVocabulary
				findErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
					Where("user_id = ? AND "+col+" = ?", sid, ref.ItemID).
					First(&uv).Error
				if errors.Is(findErr, gorm.ErrRecordNotFound) {
					uv = entities.UserVocabulary{
						UserID:         sid,
						IsDifficult:    true,
						EaseFactor:     2.50,
						IntervalDays:   1,
						NextReviewDate: &nowUTC,
					}
					if ref.ItemKind == domainRepo.VocabularyItemKindCatalog {
						idCopy := ref.ItemID
						uv.VocabularyItemID = &idCopy
					} else {
						idCopy := ref.ItemID
						uv.ContentBankItemID = &idCopy
					}
					if err := tx.Create(&uv).Error; err != nil {
						return err
					}
					scheduled++
					continue
				}
				if findErr != nil {
					return findErr
				}

				uv.IsDifficult = true
				uv.NextReviewDate = &nowUTC
				if uv.EaseFactor <= 0 {
					uv.EaseFactor = 2.50
				}
				if err := tx.Save(&uv).Error; err != nil {
					return err
				}
				scheduled++
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return scheduled, nil
}

func (s *MySQLReinforceStore) resolveTerm(ctx context.Context, input notificationdispatch.ReinforceTermInput) (resolvedTermRef, bool) {
	itemID := strings.TrimSpace(input.ItemID)
	kind := strings.TrimSpace(input.ItemKind)

	if itemID != "" {
		if kind == domainRepo.VocabularyItemKindCatalog {
			var count int64
			if s.db.WithContext(ctx).Table("vocabulary_items").Where("id = ?", itemID).Limit(1).Count(&count).Error == nil && count > 0 {
				return resolvedTermRef{ItemID: itemID, ItemKind: domainRepo.VocabularyItemKindCatalog}, true
			}
		}
		var cbCount int64
		if s.db.WithContext(ctx).Table("content_bank_items").Where("id = ?", itemID).Limit(1).Count(&cbCount).Error == nil && cbCount > 0 {
			return resolvedTermRef{ItemID: itemID, ItemKind: domainRepo.VocabularyItemKindContentBank}, true
		}
		if kind == "" {
			var vCount int64
			if s.db.WithContext(ctx).Table("vocabulary_items").Where("id = ?", itemID).Limit(1).Count(&vCount).Error == nil && vCount > 0 {
				return resolvedTermRef{ItemID: itemID, ItemKind: domainRepo.VocabularyItemKindCatalog}, true
			}
		}
	}

	term := strings.ToLower(strings.TrimSpace(input.Term))
	if term == "" {
		return resolvedTermRef{}, false
	}
	var foundID string
	if err := s.db.WithContext(ctx).Table("content_bank_items").
		Select("id").Where("LOWER(target_text) = ?", term).Limit(1).Scan(&foundID).Error; err == nil && foundID != "" {
		return resolvedTermRef{ItemID: foundID, ItemKind: domainRepo.VocabularyItemKindContentBank}, true
	}
	if err := s.db.WithContext(ctx).Table("vocabulary_items").
		Select("id").Where("LOWER(english) = ?", term).Limit(1).Scan(&foundID).Error; err == nil && foundID != "" {
		return resolvedTermRef{ItemID: foundID, ItemKind: domainRepo.VocabularyItemKindCatalog}, true
	}
	return resolvedTermRef{}, false
}
