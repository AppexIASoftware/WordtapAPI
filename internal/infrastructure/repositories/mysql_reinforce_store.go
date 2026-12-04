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

	uniqueStudents := dedupeTrimmedIDs(studentIDs)
	if len(uniqueStudents) == 0 {
		return 0, nil
	}

	cbIDs, vocabIDs := splitResolvedTermIDs(resolved)

	scheduled := 0
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := applyReinforceItemFilter(tx.Where("user_id IN ?", uniqueStudents), cbIDs, vocabIDs)

		var existingRows []entities.UserVocabulary
		if err := q.Find(&existingRows).Error; err != nil {
			return err
		}

		existingMap := make(map[string]entities.UserVocabulary, len(existingRows))
		for _, row := range existingRows {
			if itemID, itemKind, ok := extractUserVocabItemRef(row); ok {
				existingMap[row.UserID+"|"+itemKind+"|"+itemID] = row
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

		if err := markReinforceRowsDue(tx, updateIDs, fixEaseIDs, nowUTC); err != nil {
			return err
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

// ScheduleExistingTermsPerStudent updates only pre-existing practiced SM-2 rows (times_seen > 0,
// non-mastered, needing review/reinforcement) in accessible courses per student, never creating new rows.
func (s *MySQLReinforceStore) ScheduleExistingTermsPerStudent(
	ctx context.Context,
	studentIDs []string,
	terms []notificationdispatch.ReinforceTermInput,
	nowUTC time.Time,
) (map[string][]notificationdispatch.ReinforceTermInput, error) {
	out := make(map[string][]notificationdispatch.ReinforceTermInput)
	resolved := s.resolveTermsBatch(ctx, terms)
	if len(resolved) == 0 {
		return out, nil
	}

	uniqueStudents := dedupeTrimmedIDs(studentIDs)
	if len(uniqueStudents) == 0 {
		return out, nil
	}

	cbIDs, vocabIDs := splitResolvedTermIDs(resolved)

	itemCourses, err := loadItemLinkedCourseIDs(ctx, s.db, cbIDs, vocabIDs)
	if err != nil {
		return nil, err
	}
	accessibleByStudent, err := loadAccessibleCoursesByStudent(ctx, s.db, uniqueStudents, collectUniqueLinkedCourses(itemCourses), nowUTC)
	if err != nil {
		return nil, err
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := applyReinforceItemFilter(
			tx.Where("user_id IN ? AND times_seen > 0", uniqueStudents).
				Where("NOT (repetition_number >= 3 AND interval_days >= 7)").
				Where("(is_difficult = ? OR ease_factor < ? OR times_seen > times_correct OR next_review_date IS NULL OR next_review_date <= ?)", true, 2.3, nowUTC),
			cbIDs, vocabIDs,
		)

		var rows []entities.UserVocabulary
		if err := q.Find(&rows).Error; err != nil {
			return err
		}

		updateIDs := make([]string, 0, len(rows))
		fixEaseIDs := make([]string, 0)
		seenStudentItem := make(map[string]struct{}, len(rows))
		for _, row := range rows {
			itemID, itemKind, ok := extractUserVocabItemRef(row)
			if !ok {
				continue
			}

			key := itemKind + ":" + itemID
			if !studentHasItemAccess(accessibleByStudent[row.UserID], itemCourses[key]) {
				continue
			}

			updateIDs = append(updateIDs, row.ID)
			if row.EaseFactor <= 0 {
				fixEaseIDs = append(fixEaseIDs, row.ID)
			}
			dedupKey := row.UserID + "|" + key
			if _, exists := seenStudentItem[dedupKey]; !exists {
				seenStudentItem[dedupKey] = struct{}{}
				out[row.UserID] = append(out[row.UserID], notificationdispatch.ReinforceTermInput{
					ItemID:   itemID,
					ItemKind: itemKind,
				})
			}
		}

		return markReinforceRowsDue(tx, updateIDs, fixEaseIDs, nowUTC)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func dedupeTrimmedIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func splitResolvedTermIDs(resolved []resolvedTermRef) (cbIDs, vocabIDs []string) {
	for _, ref := range resolved {
		if ref.ItemKind == domainRepo.VocabularyItemKindCatalog {
			vocabIDs = append(vocabIDs, ref.ItemID)
		} else {
			cbIDs = append(cbIDs, ref.ItemID)
		}
	}
	return cbIDs, vocabIDs
}

func applyReinforceItemFilter(q *gorm.DB, cbIDs, vocabIDs []string) *gorm.DB {
	switch {
	case len(cbIDs) > 0 && len(vocabIDs) > 0:
		return q.Where("(content_bank_item_id IN ? OR vocabulary_item_id IN ?)", cbIDs, vocabIDs)
	case len(cbIDs) > 0:
		return q.Where("content_bank_item_id IN ?", cbIDs)
	default:
		return q.Where("vocabulary_item_id IN ?", vocabIDs)
	}
}

func extractUserVocabItemRef(row entities.UserVocabulary) (itemID, itemKind string, ok bool) {
	if row.ContentBankItemID != nil && *row.ContentBankItemID != "" {
		return *row.ContentBankItemID, domainRepo.VocabularyItemKindContentBank, true
	}
	if row.VocabularyItemID != nil && *row.VocabularyItemID != "" {
		return *row.VocabularyItemID, domainRepo.VocabularyItemKindCatalog, true
	}
	return "", "", false
}

func markReinforceRowsDue(tx *gorm.DB, updateIDs, fixEaseIDs []string, nowUTC time.Time) error {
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
	return nil
}

func collectUniqueLinkedCourses(itemCourses map[string][]string) []string {
	set := make(map[string]struct{})
	for _, cids := range itemCourses {
		for _, cid := range cids {
			set[cid] = struct{}{}
		}
	}
	out := make([]string, 0, len(set))
	for cid := range set {
		out = append(out, cid)
	}
	return out
}

func studentHasItemAccess(allowed map[string]struct{}, linkedCourses []string) bool {
	if len(linkedCourses) == 0 {
		return true
	}
	for _, cid := range linkedCourses {
		if _, ok := allowed[cid]; ok {
			return true
		}
	}
	return false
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
