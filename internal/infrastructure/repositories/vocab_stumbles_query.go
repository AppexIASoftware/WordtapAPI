package repositories

import (
	"context"
	"sort"
	"strings"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"gorm.io/gorm"
)

type stumblesAggOpts struct {
	StudentIDs       []string
	FilterActiveOnly bool
	CourseIDs        []string
	Level            string
	Search           string
	MinFailRate      int
	Limit            int
}

type aggregatedStumbleRow struct {
	ItemID           string  `gorm:"column:item_id"`
	ItemKind         string  `gorm:"column:item_kind"`
	Term             string  `gorm:"column:term"`
	Translation      string  `gorm:"column:translation"`
	TotalAttempts    int     `gorm:"column:total_attempts"`
	TotalCorrect     int     `gorm:"column:total_correct"`
	AffectedStudents int     `gorm:"column:affected_students"`
	HasDifficult     int     `gorm:"column:has_difficult"`
	AvgEaseFactor    float64 `gorm:"column:avg_ease_factor"`
	FailRate         int     `gorm:"-"`
	CourseID         string  `gorm:"-"`
	CourseTitle      string  `gorm:"-"`
}

// queryAggregatedStumbles aggregates SM-2 stumble metrics across user_vocabularies
// without join-multiplying attempts when items belong to multiple lessons.
func queryAggregatedStumbles(
	ctx context.Context,
	db *gorm.DB,
	opts stumblesAggOpts,
) ([]aggregatedStumbleRow, error) {
	if opts.Limit <= 0 || opts.Limit > 100 {
		opts.Limit = 24
	}

	q := db.WithContext(ctx).
		Table("user_vocabularies uv").
		Joins("LEFT JOIN content_bank_items cbi ON cbi.id = uv.content_bank_item_id").
		Joins("LEFT JOIN vocabulary_items vi ON vi.id = uv.vocabulary_item_id").
		Where("uv.times_seen > 0 AND COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') <> ''")

	if len(opts.StudentIDs) > 0 {
		q = q.Where("uv.user_id IN ?", opts.StudentIDs)
	} else {
		joinClause := "INNER JOIN users u ON u.id = uv.user_id AND u.role = ?"
		args := []any{entities.RoleStudent}
		if opts.FilterActiveOnly {
			joinClause += " AND u.is_active = ?"
			args = append(args, true)
		}
		q = q.Joins(joinClause, args...)
		if lvl := strings.ToLower(strings.TrimSpace(opts.Level)); lvl != "" {
			q = q.Where("LOWER(u.learning_level) LIKE ?", "%"+lvl+"%")
		}
	}

	if len(opts.CourseIDs) > 0 {
		q = scopeVocabToCourses(opts.CourseIDs)(q)
	}

	if search := strings.ToLower(strings.TrimSpace(opts.Search)); search != "" {
		like := "%" + search + "%"
		q = q.Where(
			"(LOWER(COALESCE(cbi.target_text, vi.english, '')) LIKE ? OR LOWER(COALESCE(cbi.prompt_text, vi.spanish, '')) LIKE ?)",
			like, like,
		)
	}

	var rows []aggregatedStumbleRow
	err := q.Select(`COALESCE(NULLIF(uv.content_bank_item_id, ''), NULLIF(uv.vocabulary_item_id, ''), '') AS item_id,
			CASE WHEN uv.content_bank_item_id IS NOT NULL AND uv.content_bank_item_id <> '' THEN 'content_bank' ELSE 'vocabulary' END AS item_kind,
			COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') AS term,
			COALESCE(NULLIF(cbi.prompt_text, ''), NULLIF(vi.spanish, ''), '') AS translation,
			COALESCE(SUM(uv.times_seen), 0) AS total_attempts,
			COALESCE(SUM(uv.times_correct), 0) AS total_correct,
			COUNT(DISTINCT CASE WHEN (uv.times_seen > uv.times_correct OR uv.is_difficult = 1 OR uv.ease_factor < 2.3) THEN uv.user_id END) AS affected_students,
			MAX(CASE WHEN (uv.is_difficult = 1 OR uv.ease_factor < 2.3) AND NOT (uv.repetition_number >= 3 AND uv.interval_days >= 7) THEN 1 ELSE 0 END) AS has_difficult,
			COALESCE(AVG(uv.ease_factor), 2.50) AS avg_ease_factor`).
		Group("item_kind, item_id, term, translation").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	metaMap := loadItemCourseMeta(ctx, db, opts.CourseIDs)
	filtered := make([]aggregatedStumbleRow, 0, len(rows))
	for _, row := range rows {
		if row.ItemID == "" || row.TotalAttempts <= 0 {
			continue
		}
		fails := row.TotalAttempts - row.TotalCorrect
		if fails < 0 {
			fails = 0
		}
		failRate := roundedPercent(fails, row.TotalAttempts)
		if !matchesStumbleThreshold(failRate, row.HasDifficult, row.AffectedStudents, opts.MinFailRate) {
			continue
		}
		row.FailRate = failRate
		if meta, ok := metaMap[row.ItemKind+":"+row.ItemID]; ok {
			row.CourseID = meta.CourseID
			row.CourseTitle = meta.CourseTitle
		}
		filtered = append(filtered, row)
	}

	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].FailRate != filtered[j].FailRate {
			return filtered[i].FailRate > filtered[j].FailRate
		}
		if filtered[i].AffectedStudents != filtered[j].AffectedStudents {
			return filtered[i].AffectedStudents > filtered[j].AffectedStudents
		}
		if filtered[i].TotalAttempts != filtered[j].TotalAttempts {
			return filtered[i].TotalAttempts > filtered[j].TotalAttempts
		}
		return filtered[i].Term < filtered[j].Term
	})
	if len(filtered) > opts.Limit {
		filtered = filtered[:opts.Limit]
	}
	return filtered, nil
}

func matchesStumbleThreshold(failRate, hasDifficult, affectedStudents, minFailRate int) bool {
	if minFailRate < 0 {
		return hasDifficult > 0
	}
	if minFailRate == 0 {
		return hasDifficult > 0 || failRate > 0 || affectedStudents > 0
	}
	return failRate >= minFailRate
}

// findStrugglingStudentIDs returns the subset of studentIDs who failed or struggled on
// the specified terms OR hold < 75% accuracy in the provided course scope.
func findStrugglingStudentIDs(
	ctx context.Context,
	db *gorm.DB,
	studentIDs []string,
	courseIDs []string,
	terms []notificationdispatch.ReinforceTermInput,
) ([]string, error) {
	if len(studentIDs) == 0 {
		return []string{}, nil
	}
	matched := make(map[string]struct{})

	itemIDs := make([]string, 0, len(terms))
	lowerTerms := make([]string, 0, len(terms))
	for _, t := range terms {
		if id := strings.TrimSpace(t.ItemID); id != "" {
			itemIDs = append(itemIDs, id)
		}
		if term := strings.ToLower(strings.TrimSpace(t.Term)); term != "" {
			lowerTerms = append(lowerTerms, term)
		}
	}

	if len(itemIDs) > 0 || len(lowerTerms) > 0 {
		q := db.WithContext(ctx).
			Table("user_vocabularies uv").
			Joins("LEFT JOIN content_bank_items cbi ON cbi.id = uv.content_bank_item_id").
			Joins("LEFT JOIN vocabulary_items vi ON vi.id = uv.vocabulary_item_id").
			Where("uv.user_id IN ? AND uv.times_seen > 0 AND (uv.is_difficult = 1 OR uv.ease_factor < 2.3 OR uv.times_seen > uv.times_correct)", studentIDs)

		switch {
		case len(itemIDs) > 0 && len(lowerTerms) > 0:
			q = q.Where("(uv.content_bank_item_id IN ? OR uv.vocabulary_item_id IN ? OR LOWER(COALESCE(cbi.target_text, vi.english, '')) IN ?)", itemIDs, itemIDs, lowerTerms)
		case len(itemIDs) > 0:
			q = q.Where("(uv.content_bank_item_id IN ? OR uv.vocabulary_item_id IN ?)", itemIDs, itemIDs)
		default:
			q = q.Where("LOWER(COALESCE(cbi.target_text, vi.english, '')) IN ?", lowerTerms)
		}

		var termMatchIDs []string
		if err := q.Distinct().Pluck("uv.user_id", &termMatchIDs).Error; err != nil {
			return nil, err
		}
		for _, sid := range termMatchIDs {
			matched[sid] = struct{}{}
		}
	}

	accQuery := db.WithContext(ctx).Table("user_vocabularies uv")
	if len(courseIDs) > 0 {
		accQuery = scopeVocabToCourses(courseIDs)(accQuery)
	}
	var rows []struct {
		UserID       string `gorm:"column:user_id"`
		TotalSeen    int    `gorm:"column:total_seen"`
		TotalCorrect int    `gorm:"column:total_correct"`
	}
	if err := accQuery.
		Select("uv.user_id, COALESCE(SUM(uv.times_seen), 0) AS total_seen, COALESCE(SUM(uv.times_correct), 0) AS total_correct").
		Where("uv.user_id IN ? AND uv.times_seen > 0", studentIDs).
		Group("uv.user_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if roundedPercent(row.TotalCorrect, row.TotalSeen) < 75 {
			matched[row.UserID] = struct{}{}
		}
	}

	filtered := make([]string, 0, len(matched))
	for _, sid := range studentIDs {
		if _, ok := matched[sid]; ok {
			filtered = append(filtered, sid)
		}
	}
	return filtered, nil
}
