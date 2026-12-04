package repositories

import (
	"context"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"gorm.io/gorm"
)

type itemOriginMeta struct {
	CourseID    string
	CourseTitle string
	LessonID    string
	LessonTitle string
}

// GetReviewInsights retrieves the authenticated learner's SM-2 summary and filtered vocabulary items
// optionally scoped by course or enrolled classroom.
func (r *MySQLUserVocabularyRepository) GetReviewInsights(
	ctx context.Context,
	opts domainRepo.ReviewInsightsQueryOptions,
) (*domainRepo.ReviewInsightsResult, error) {
	out := &domainRepo.ReviewInsightsResult{
		Items: []domainRepo.ReviewInsightItem{},
	}

	courseIDs, allowed, err := resolveInsightsCourseScope(ctx, r.db, opts.UserID, opts.CourseID, opts.ClassroomID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return out, nil
	}

	asOf := opts.AsOf.UTC()
	if asOf.IsZero() {
		asOf = time.Now().UTC()
	}

	summaryBase := r.db.WithContext(ctx).Table("user_vocabularies uv").Where("uv.user_id = ? AND uv.times_seen > 0", opts.UserID)
	if len(courseIDs) > 0 {
		summaryBase = scopeAccessibleVocabToCourses(courseIDs, asOf)(summaryBase)
	}

	var agg struct {
		TotalTracked   int `gorm:"column:total_tracked"`
		DueCount       int `gorm:"column:due_count"`
		DifficultCount int `gorm:"column:difficult_count"`
		PendingCount   int `gorm:"column:pending_count"`
		MasteredCount  int `gorm:"column:mastered_count"`
		TotalSeen      int `gorm:"column:total_seen"`
		TotalCorrect   int `gorm:"column:total_correct"`
	}
	err = summaryBase.Select(`COALESCE(SUM(1), 0) AS total_tracked,
		COALESCE(SUM(CASE WHEN uv.next_review_date IS NULL OR uv.next_review_date <= ? THEN 1 ELSE 0 END), 0) AS due_count,
		COALESCE(SUM(CASE WHEN (uv.is_difficult = 1 OR uv.ease_factor < 2.3) AND NOT (uv.repetition_number >= 3 AND uv.interval_days >= 7) THEN 1 ELSE 0 END), 0) AS difficult_count,
		COALESCE(SUM(CASE WHEN (uv.next_review_date IS NULL OR uv.next_review_date <= ?) OR ((uv.is_difficult = 1 OR uv.ease_factor < 2.3) AND NOT (uv.repetition_number >= 3 AND uv.interval_days >= 7)) THEN 1 ELSE 0 END), 0) AS pending_count,
		COALESCE(SUM(CASE WHEN uv.repetition_number >= 3 AND uv.interval_days >= 7 THEN 1 ELSE 0 END), 0) AS mastered_count,
		COALESCE(SUM(uv.times_seen), 0) AS total_seen,
		COALESCE(SUM(uv.times_correct), 0) AS total_correct`, asOf, asOf).
		Scan(&agg).Error
	if err != nil {
		return nil, err
	}
	out.Summary = domainRepo.ReviewInsightsSummary{
		DueCount:       agg.DueCount,
		DifficultCount: agg.DifficultCount,
		PendingCount:   agg.PendingCount,
		MasteredCount:  agg.MasteredCount,
		TotalTracked:   agg.TotalTracked,
		AccuracyPct:    roundedPercent(agg.TotalCorrect, agg.TotalSeen),
	}

	itemsQ := r.db.WithContext(ctx).
		Table("user_vocabularies uv").
		Joins("LEFT JOIN content_bank_items cbi ON cbi.id = uv.content_bank_item_id").
		Joins("LEFT JOIN vocabulary_items vi ON vi.id = uv.vocabulary_item_id").
		Where("uv.user_id = ? AND uv.times_seen > 0 AND COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') <> ''", opts.UserID)
	if len(courseIDs) > 0 {
		itemsQ = scopeAccessibleVocabToCourses(courseIDs, asOf)(itemsQ)
	}

	switch opts.Filter {
	case domainRepo.ReviewFilterDue:
		itemsQ = itemsQ.Where("(uv.next_review_date IS NULL OR uv.next_review_date <= ?)", asOf).
			Order("uv.is_difficult DESC, uv.next_review_date ASC, uv.ease_factor ASC")
	case domainRepo.ReviewFilterDifficult:
		itemsQ = itemsQ.Where("(uv.is_difficult = 1 OR uv.ease_factor < 2.3 OR uv.times_seen > uv.times_correct) AND NOT (uv.repetition_number >= 3 AND uv.interval_days >= 7)").
			Order("uv.is_difficult DESC, (uv.times_seen - uv.times_correct) DESC, uv.ease_factor ASC")
	case domainRepo.ReviewFilterMastered:
		itemsQ = itemsQ.Where("uv.repetition_number >= 3 AND uv.interval_days >= 7").
			Order("uv.interval_days DESC, uv.last_reviewed_at DESC")
	default:
		itemsQ = itemsQ.Order("uv.is_difficult DESC, uv.next_review_date ASC, uv.ease_factor ASC")
	}

	var rows []struct {
		ItemID           string     `gorm:"column:item_id"`
		ItemKind         string     `gorm:"column:item_kind"`
		Term             string     `gorm:"column:term"`
		Translation      string     `gorm:"column:translation"`
		IPA              string     `gorm:"column:ipa"`
		Explanation      string     `gorm:"column:explanation"`
		TimesSeen        int        `gorm:"column:times_seen"`
		TimesCorrect     int        `gorm:"column:times_correct"`
		IsDifficult      bool       `gorm:"column:is_difficult"`
		EaseFactor       float64    `gorm:"column:ease_factor"`
		IntervalDays     int        `gorm:"column:interval_days"`
		RepetitionNumber int        `gorm:"column:repetition_number"`
		NextReviewDate   *time.Time `gorm:"column:next_review_date"`
	}
	if err := itemsQ.Select(`COALESCE(NULLIF(uv.content_bank_item_id, ''), NULLIF(uv.vocabulary_item_id, ''), '') AS item_id,
			CASE WHEN uv.content_bank_item_id IS NOT NULL AND uv.content_bank_item_id <> '' THEN 'content_bank' ELSE 'vocabulary' END AS item_kind,
			COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') AS term,
			COALESCE(NULLIF(cbi.prompt_text, ''), NULLIF(vi.spanish, ''), '') AS translation,
			COALESCE(NULLIF(cbi.ip_a, ''), NULLIF(vi.pronunciation, ''), '') AS ipa,
			COALESCE(NULLIF(cbi.explanation, ''), NULLIF(vi.definition, ''), '') AS explanation,
			uv.times_seen, uv.times_correct, uv.is_difficult, uv.ease_factor, uv.interval_days, uv.repetition_number, uv.next_review_date`).
		Limit(opts.Limit).
		Scan(&rows).Error; err != nil {
		return nil, err
	}

	cbIDs := make([]string, 0, len(rows))
	vocabIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.ItemID == "" {
			continue
		}
		if row.ItemKind == domainRepo.VocabularyItemKindContentBank {
			cbIDs = append(cbIDs, row.ItemID)
		} else {
			vocabIDs = append(vocabIDs, row.ItemID)
		}
	}
	origins := loadItemLessonCourseMeta(ctx, r.db, cbIDs, vocabIDs, courseIDs)

	for _, row := range rows {
		if row.ItemID == "" {
			continue
		}
		fails := row.TimesSeen - row.TimesCorrect
		if fails < 0 {
			fails = 0
		}
		meta := origins[row.ItemKind+":"+row.ItemID]
		out.Items = append(out.Items, domainRepo.ReviewInsightItem{
			ItemID:           row.ItemID,
			ItemKind:         row.ItemKind,
			Term:             row.Term,
			Translation:      row.Translation,
			IPA:              row.IPA,
			Explanation:      row.Explanation,
			TimesSeen:        row.TimesSeen,
			TimesCorrect:     row.TimesCorrect,
			FailCount:        fails,
			AccuracyPct:      roundedPercent(row.TimesCorrect, row.TimesSeen),
			IsDifficult:      row.IsDifficult,
			MasteryState:     classifyMasteryState(row.IsDifficult, row.EaseFactor, row.RepetitionNumber, row.IntervalDays, fails),
			EaseFactor:       row.EaseFactor,
			IntervalDays:     row.IntervalDays,
			RepetitionNumber: row.RepetitionNumber,
			NextReviewDate:   row.NextReviewDate,
			CourseID:         meta.CourseID,
			CourseTitle:      meta.CourseTitle,
			LessonID:         meta.LessonID,
			LessonTitle:      meta.LessonTitle,
		})
	}
	return out, nil
}

func resolveInsightsCourseScope(
	ctx context.Context,
	db *gorm.DB,
	userID, courseID, classroomID string,
) ([]string, bool, error) {
	if classroomID == "" {
		if courseID == "" {
			return nil, true, nil
		}
		return []string{courseID}, true, nil
	}

	var cls entities.Classroom
	err := db.WithContext(ctx).
		Joins("JOIN classroom_enrollments ce ON ce.classroom_id = classrooms.id").
		Where("classrooms.id = ? AND ce.student_id = ? AND classrooms.is_active = ?", classroomID, userID, true).
		First(&cls).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, false, nil
		}
		return nil, false, err
	}

	ids := assignedCourseIDs(cls)
	if len(ids) == 0 {
		return nil, false, nil
	}
	if courseID != "" {
		found := false
		for _, id := range ids {
			if id == courseID {
				found = true
				break
			}
		}
		if !found {
			return nil, false, nil
		}
		return []string{courseID}, true, nil
	}
	return ids, true, nil
}

func loadItemLessonCourseMeta(
	ctx context.Context,
	db *gorm.DB,
	cbIDs, vocabIDs, courseFilter []string,
) map[string]itemOriginMeta {
	out := make(map[string]itemOriginMeta)
	if len(cbIDs) == 0 && len(vocabIDs) == 0 {
		return out
	}
	q := db.WithContext(ctx).
		Table("lesson_items li").
		Select("li.content_bank_item_id, li.vocabulary_item_id, l.course_id, COALESCE(c.title, '') AS course_title, l.id AS lesson_id, COALESCE(l.title, '') AS lesson_title").
		Joins("INNER JOIN lessons l ON l.id = li.lesson_id").
		Joins("INNER JOIN courses c ON c.id = l.course_id").
		Where("c.status = ? AND l.status = ?", entities.ContentStatusPublished, entities.ContentStatusPublished)

	if len(courseFilter) > 0 {
		q = q.Where("l.course_id IN ?", courseFilter)
	}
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
		CourseTitle       string  `gorm:"column:course_title"`
		LessonID          string  `gorm:"column:lesson_id"`
		LessonTitle       string  `gorm:"column:lesson_title"`
	}
	if err := q.Order("l.sort_order ASC, li.sort_order ASC").Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		meta := itemOriginMeta{
			CourseID:    r.CourseID,
			CourseTitle: r.CourseTitle,
			LessonID:    r.LessonID,
			LessonTitle: r.LessonTitle,
		}
		if r.ContentBankItemID != nil && *r.ContentBankItemID != "" {
			key := domainRepo.VocabularyItemKindContentBank + ":" + *r.ContentBankItemID
			if _, ok := out[key]; !ok {
				out[key] = meta
			}
		}
		if r.VocabularyItemID != nil && *r.VocabularyItemID != "" {
			key := domainRepo.VocabularyItemKindCatalog + ":" + *r.VocabularyItemID
			if _, ok := out[key]; !ok {
				out[key] = meta
			}
		}
	}
	return out
}

func classifyMasteryState(isDifficult bool, easeFactor float64, rep, intervalDays, fails int) string {
	if rep >= 3 && intervalDays >= 7 {
		return "mastered"
	}
	if isDifficult || easeFactor < 2.3 || (fails > 0 && rep == 0) {
		return "reinforce"
	}
	return "learning"
}
