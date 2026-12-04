package repositories

import (
	"context"
	"strings"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"gorm.io/gorm"
)

func loadItemLinkedCourseIDs(
	ctx context.Context,
	db *gorm.DB,
	cbIDs, vocabIDs []string,
) (map[string][]string, error) {
	out := make(map[string][]string)
	if len(cbIDs) == 0 && len(vocabIDs) == 0 {
		return out, nil
	}

	q := db.WithContext(ctx).
		Table("lesson_items li").
		Select("li.content_bank_item_id, li.vocabulary_item_id, l.course_id").
		Joins("INNER JOIN lessons l ON l.id = li.lesson_id").
		Joins("INNER JOIN courses c ON c.id = l.course_id").
		Where("c.status = ? AND l.status = ?", entities.ContentStatusPublished, entities.ContentStatusPublished)

	switch {
	case len(cbIDs) > 0 && len(vocabIDs) > 0:
		q = q.Where("(li.content_bank_item_id IN ? OR li.vocabulary_item_id IN ?)", cbIDs, vocabIDs)
	case len(cbIDs) > 0:
		q = q.Where("li.content_bank_item_id IN ?", cbIDs)
	default:
		q = q.Where("li.vocabulary_item_id IN ?", vocabIDs)
	}

	var rows []struct {
		ContentBankItemID *string `gorm:"column:content_bank_item_id"`
		VocabularyItemID  *string `gorm:"column:vocabulary_item_id"`
		CourseID          string  `gorm:"column:course_id"`
	}
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}

	seen := make(map[string]map[string]struct{})
	addLink := func(key, courseID string) {
		if courseID == "" {
			return
		}
		if _, ok := seen[key]; !ok {
			seen[key] = make(map[string]struct{})
		}
		if _, exists := seen[key][courseID]; exists {
			return
		}
		seen[key][courseID] = struct{}{}
		out[key] = append(out[key], courseID)
	}

	for _, r := range rows {
		if r.ContentBankItemID != nil && *r.ContentBankItemID != "" {
			addLink(domainRepo.VocabularyItemKindContentBank+":"+*r.ContentBankItemID, r.CourseID)
		}
		if r.VocabularyItemID != nil && *r.VocabularyItemID != "" {
			addLink(domainRepo.VocabularyItemKindCatalog+":"+*r.VocabularyItemID, r.CourseID)
		}
	}
	return out, nil
}

func loadAccessibleCoursesByStudent(
	ctx context.Context,
	db *gorm.DB,
	studentIDs, courseIDs []string,
	nowUTC time.Time,
) (map[string]map[string]struct{}, error) {
	out := make(map[string]map[string]struct{}, len(studentIDs))
	for _, sid := range studentIDs {
		out[sid] = make(map[string]struct{})
	}
	if len(studentIDs) == 0 || len(courseIDs) == 0 {
		return out, nil
	}

	var courseRows []struct {
		ID         string `gorm:"column:id"`
		OwnerType  string `gorm:"column:owner_type"`
		AccessTier string `gorm:"column:access_tier"`
		PriceCents int64  `gorm:"column:price_cents"`
	}
	if err := db.WithContext(ctx).
		Table("courses").
		Select("id, owner_type, access_tier, price_cents").
		Where("id IN ? AND status = ?", courseIDs, entities.ContentStatusPublished).
		Scan(&courseRows).Error; err != nil {
		return nil, err
	}

	paidTeacherIDs := make([]string, 0)
	for _, c := range courseRows {
		isPaidTeacher := strings.EqualFold(strings.TrimSpace(c.OwnerType), string(entities.OwnerTypeTeacher)) &&
			c.PriceCents > 0 &&
			!strings.EqualFold(strings.TrimSpace(c.AccessTier), string(entities.AccessTierFree))
		if !isPaidTeacher {
			for _, sid := range studentIDs {
				out[sid][c.ID] = struct{}{}
			}
			continue
		}
		paidTeacherIDs = append(paidTeacherIDs, c.ID)
	}

	if len(paidTeacherIDs) == 0 {
		return out, nil
	}

	var entRows []struct {
		UserID   string  `gorm:"column:user_id"`
		CourseID *string `gorm:"column:course_id"`
	}
	if err := db.WithContext(ctx).
		Table("user_entitlements").
		Select("user_id, course_id").
		Where("user_id IN ? AND is_active = ? AND (ends_at IS NULL OR ends_at > ?) AND course_id IN ?", studentIDs, true, nowUTC, paidTeacherIDs).
		Scan(&entRows).Error; err != nil {
		return nil, err
	}

	for _, e := range entRows {
		targetMap := out[e.UserID]
		if targetMap == nil {
			continue
		}
		if e.CourseID != nil && *e.CourseID != "" {
			targetMap[*e.CourseID] = struct{}{}
		}
	}
	return out, nil
}

const accessibleCourseSQL = `(
	c.owner_type <> ?
	OR c.price_cents <= 0
	OR c.access_tier = ?
	OR EXISTS (
		SELECT 1 FROM user_entitlements ue
		WHERE ue.user_id = uv.user_id
		AND ue.course_id = c.id
		AND ue.is_active = 1
		AND (ue.ends_at IS NULL OR ue.ends_at > ?)
	)
)`

func applyAccessibleCourseFilter(q *gorm.DB, asOf time.Time) *gorm.DB {
	return q.Where(accessibleCourseSQL, string(entities.OwnerTypeTeacher), string(entities.AccessTierFree), asOf)
}

func scopeAccessibleVocabToCourses(courseIDs []string, asOf time.Time) func(*gorm.DB) *gorm.DB {
	return func(q *gorm.DB) *gorm.DB {
		return q.Where(`EXISTS (
			SELECT 1
			FROM lesson_items li
			INNER JOIN lessons l ON l.id = li.lesson_id
			INNER JOIN courses c ON c.id = l.course_id
			WHERE l.course_id IN ?
			AND c.status = ?
			AND l.status = ?
			AND `+accessibleCourseSQL+`
			AND (
				(uv.content_bank_item_id IS NOT NULL AND uv.content_bank_item_id <> '' AND li.content_bank_item_id = uv.content_bank_item_id)
				OR (uv.vocabulary_item_id IS NOT NULL AND uv.vocabulary_item_id <> '' AND li.vocabulary_item_id = uv.vocabulary_item_id)
			)
		)`, courseIDs, entities.ContentStatusPublished, entities.ContentStatusPublished, string(entities.OwnerTypeTeacher), string(entities.AccessTierFree), asOf)
	}
}
