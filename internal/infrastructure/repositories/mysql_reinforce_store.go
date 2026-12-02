package repositories

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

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

// ScheduleTermsForStudents resolves target terms and sets next_review_date = nowUTC and is_difficult = true
// using batched lookups and writes inside a single transaction.
func (s *MySQLReinforceStore) ScheduleTermsForStudents(
	ctx context.Context,
	studentIDs []string,
	terms []notificationdispatch.ReinforceTermInput,
	nowUTC time.Time,
) (int, error) {
	resolved := s.resolveTermsBatch(ctx, terms)
	if len(resolved) == 0 {
		return 0, nil
	}

	uniqueStudents := make([]string, 0, len(studentIDs))
	seenStudents := make(map[string]struct{}, len(studentIDs))
	for _, raw := range studentIDs {
		sid := strings.TrimSpace(raw)
		if sid == "" {
			continue
		}
		if _, exists := seenStudents[sid]; !exists {
			seenStudents[sid] = struct{}{}
			uniqueStudents = append(uniqueStudents, sid)
		}
	}
	if len(uniqueStudents) == 0 {
		return 0, nil
	}

	var cbIDs, vocabIDs []string
	for _, ref := range resolved {
		if ref.ItemKind == domainRepo.VocabularyItemKindCatalog {
			vocabIDs = append(vocabIDs, ref.ItemID)
		} else {
			cbIDs = append(cbIDs, ref.ItemID)
		}
	}

	scheduled := 0
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Where("user_id IN ?", uniqueStudents)
		switch {
		case len(cbIDs) > 0 && len(vocabIDs) > 0:
			q = q.Where("(content_bank_item_id IN ? OR vocabulary_item_id IN ?)", cbIDs, vocabIDs)
		case len(cbIDs) > 0:
			q = q.Where("content_bank_item_id IN ?", cbIDs)
		default:
			q = q.Where("vocabulary_item_id IN ?", vocabIDs)
		}

		var existingRows []entities.UserVocabulary
		if err := q.Find(&existingRows).Error; err != nil {
			return err
		}

		existingMap := make(map[string]entities.UserVocabulary, len(existingRows))
		for _, row := range existingRows {
			if row.ContentBankItemID != nil && *row.ContentBankItemID != "" {
				existingMap[row.UserID+"|"+domainRepo.VocabularyItemKindContentBank+"|"+*row.ContentBankItemID] = row
			} else if row.VocabularyItemID != nil && *row.VocabularyItemID != "" {
				existingMap[row.UserID+"|"+domainRepo.VocabularyItemKindCatalog+"|"+*row.VocabularyItemID] = row
			}
		}

		updateIDs := make([]string, 0, len(existingRows))
		fixEaseIDs := make([]string, 0)
		toCreate := make([]entities.UserVocabulary, 0)

		for _, sid := range uniqueStudents {
			for _, ref := range resolved {
				key := sid + "|" + ref.ItemKind + "|" + ref.ItemID
				if row, ok := existingMap[key]; ok {
					updateIDs = append(updateIDs, row.ID)
					if row.EaseFactor <= 0 {
						fixEaseIDs = append(fixEaseIDs, row.ID)
					}
					continue
				}

				uv := entities.UserVocabulary{
					UserID:         sid,
					IsDifficult:    true,
					EaseFactor:     2.50,
					IntervalDays:   1,
					NextReviewDate: &nowUTC,
				}
				idCopy := ref.ItemID
				if ref.ItemKind == domainRepo.VocabularyItemKindCatalog {
					uv.VocabularyItemID = &idCopy
				} else {
					uv.ContentBankItemID = &idCopy
				}
				toCreate = append(toCreate, uv)
			}
		}

		if len(updateIDs) > 0 {
			if err := tx.Model(&entities.UserVocabulary{}).
				Where("id IN ?", updateIDs).
				Updates(map[string]any{
					"is_difficult":     true,
					"next_review_date": nowUTC,
				}).Error; err != nil {
				return err
			}
		}
		if len(fixEaseIDs) > 0 {
			if err := tx.Model(&entities.UserVocabulary{}).
				Where("id IN ?", fixEaseIDs).
				Update("ease_factor", 2.50).Error; err != nil {
				return err
			}
		}
		if len(toCreate) > 0 {
			if err := tx.CreateInBatches(&toCreate, 100).Error; err != nil {
				return err
			}
		}

		scheduled = len(updateIDs) + len(toCreate)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return scheduled, nil
}

func (s *MySQLReinforceStore) resolveTermsBatch(
	ctx context.Context,
	inputs []notificationdispatch.ReinforceTermInput,
) []resolvedTermRef {
	if len(inputs) == 0 {
		return nil
	}

	var candidateIDs, candidateTerms []string
	seenIDs := make(map[string]struct{})
	seenTerms := make(map[string]struct{})
	for _, in := range inputs {
		if id := strings.TrimSpace(in.ItemID); id != "" {
			if _, ok := seenIDs[id]; !ok {
				seenIDs[id] = struct{}{}
				candidateIDs = append(candidateIDs, id)
			}
		}
		if term := strings.ToLower(strings.TrimSpace(in.Term)); term != "" {
			if _, ok := seenTerms[term]; !ok {
				seenTerms[term] = struct{}{}
				candidateTerms = append(candidateTerms, term)
			}
		}
	}

	cbValid := make(map[string]struct{})
	vocabValid := make(map[string]struct{})
	cbByTerm := make(map[string]string)
	vocabByTerm := make(map[string]string)

	if len(candidateIDs) > 0 {
		var foundCB []string
		_ = s.db.WithContext(ctx).Table("content_bank_items").Where("id IN ?", candidateIDs).Pluck("id", &foundCB).Error
		for _, id := range foundCB {
			cbValid[id] = struct{}{}
		}
		var foundVocab []string
		_ = s.db.WithContext(ctx).Table("vocabulary_items").Where("id IN ?", candidateIDs).Pluck("id", &foundVocab).Error
		for _, id := range foundVocab {
			vocabValid[id] = struct{}{}
		}
	}

	if len(candidateTerms) > 0 {
		var cbRows []struct {
			ID         string `gorm:"column:id"`
			TargetText string `gorm:"column:target_text"`
		}
		_ = s.db.WithContext(ctx).Table("content_bank_items").
			Select("id, LOWER(target_text) AS target_text").
			Where("LOWER(target_text) IN ?", candidateTerms).
			Scan(&cbRows).Error
		for _, row := range cbRows {
			if _, exists := cbByTerm[row.TargetText]; !exists {
				cbByTerm[row.TargetText] = row.ID
			}
		}

		var vRows []struct {
			ID      string `gorm:"column:id"`
			English string `gorm:"column:english"`
		}
		_ = s.db.WithContext(ctx).Table("vocabulary_items").
			Select("id, LOWER(english) AS english").
			Where("LOWER(english) IN ?", candidateTerms).
			Scan(&vRows).Error
		for _, row := range vRows {
			if _, exists := vocabByTerm[row.English]; !exists {
				vocabByTerm[row.English] = row.ID
			}
		}
	}

	resolved := make([]resolvedTermRef, 0, len(inputs))
	seenKeys := make(map[string]struct{}, len(inputs))
	appendUnique := func(id, kind string) {
		key := kind + ":" + id
		if _, exists := seenKeys[key]; exists {
			return
		}
		seenKeys[key] = struct{}{}
		resolved = append(resolved, resolvedTermRef{ItemID: id, ItemKind: kind})
	}

	for _, in := range inputs {
		itemID := strings.TrimSpace(in.ItemID)
		kind := strings.TrimSpace(in.ItemKind)
		if itemID != "" {
			if kind == domainRepo.VocabularyItemKindCatalog {
				if _, ok := vocabValid[itemID]; ok {
					appendUnique(itemID, domainRepo.VocabularyItemKindCatalog)
					continue
				}
			}
			if _, ok := cbValid[itemID]; ok {
				appendUnique(itemID, domainRepo.VocabularyItemKindContentBank)
				continue
			}
			if kind == "" {
				if _, ok := vocabValid[itemID]; ok {
					appendUnique(itemID, domainRepo.VocabularyItemKindCatalog)
					continue
				}
			}
		}
		term := strings.ToLower(strings.TrimSpace(in.Term))
		if term == "" {
			continue
		}
		if id, ok := cbByTerm[term]; ok && id != "" {
			appendUnique(id, domainRepo.VocabularyItemKindContentBank)
			continue
		}
		if id, ok := vocabByTerm[term]; ok && id != "" {
			appendUnique(id, domainRepo.VocabularyItemKindCatalog)
		}
	}
	return resolved
}
