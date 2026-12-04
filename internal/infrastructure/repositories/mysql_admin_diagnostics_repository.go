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

// MySQLAdminDiagnosticsRepository implements AdminDiagnosticsRepository using GORM/MySQL.
type MySQLAdminDiagnosticsRepository struct {
	db *gorm.DB
}

// NewMySQLAdminDiagnosticsRepository creates a MySQLAdminDiagnosticsRepository.
func NewMySQLAdminDiagnosticsRepository(db *gorm.DB) *MySQLAdminDiagnosticsRepository {
	return &MySQLAdminDiagnosticsRepository{db: db}
}

func roundedPercent(num, den int) int {
	if den <= 0 || num <= 0 {
		return 0
	}
	pct := (num*100 + den/2) / den
	if pct > 100 {
		return 100
	}
	return pct
}

// ListStudentVocabulary returns a filtered and paginated slice of SM-2 vocabulary tracked for a student
// strictly scoped to published platform courses.
func (r *MySQLAdminDiagnosticsRepository) ListStudentVocabulary(
	ctx context.Context,
	studentID string,
	filter domainRepo.VocabularyFilterType,
	search string,
	limit, offset int,
) ([]domainRepo.AdminStudentVocabularyItem, int64, error) {
	items, total, _, err := r.ListPlatformStudentVocabulary(ctx, studentID, "", filter, search, limit, offset)
	return items, total, err
}

// ListPlatformStudentVocabulary lists student vocabulary scoped strictly to published platform courses
// and returns course filter options for Admin/Moderator 1-on-1 views.
func (r *MySQLAdminDiagnosticsRepository) ListPlatformStudentVocabulary(
	ctx context.Context,
	studentID, courseID string,
	filter domainRepo.VocabularyFilterType,
	search string,
	limit, offset int,
) ([]domainRepo.AdminStudentVocabularyItem, int64, []domainRepo.GlobalStumbleCourseOption, error) {
	var exists int64
	if err := r.db.WithContext(ctx).Table("users").
		Where("id = ? AND role = ?", studentID, entities.RoleStudent).
		Limit(1).Count(&exists).Error; err != nil {
		return nil, 0, nil, err
	}
	if exists == 0 {
		return nil, 0, nil, domainRepo.ErrStudentNotFound
	}

	courses, err := loadPublishedPlatformCourseOptions(ctx, r.db)
	if err != nil {
		return nil, 0, nil, err
	}
	if len(courses) == 0 {
		return []domainRepo.AdminStudentVocabularyItem{}, 0, courses, nil
	}

	allowed := make(map[string]struct{}, len(courses))
	targetCourseIDs := make([]string, 0, len(courses))
	for _, c := range courses {
		allowed[c.ID] = struct{}{}
		targetCourseIDs = append(targetCourseIDs, c.ID)
	}
	if clean := strings.TrimSpace(courseID); clean != "" {
		if _, ok := allowed[clean]; !ok {
			return []domainRepo.AdminStudentVocabularyItem{}, 0, courses, nil
		}
		targetCourseIDs = []string{clean}
	}

	items, total, err := queryStudentVocabulary(ctx, r.db, studentID, filter, search, limit, offset, scopeVocabToCourses(targetCourseIDs))
	return items, total, courses, err
}

func queryStudentVocabulary(
	ctx context.Context,
	db *gorm.DB,
	studentID string,
	filter domainRepo.VocabularyFilterType,
	search string,
	limit, offset int,
	scopeFn func(*gorm.DB) *gorm.DB,
) ([]domainRepo.AdminStudentVocabularyItem, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}

	base := db.WithContext(ctx).
		Table("user_vocabularies uv").
		Joins("LEFT JOIN content_bank_items cbi ON cbi.id = uv.content_bank_item_id").
		Joins("LEFT JOIN vocabulary_items vi ON vi.id = uv.vocabulary_item_id").
		Where("uv.user_id = ? AND uv.times_seen > 0 AND COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') <> ''", studentID)

	if scopeFn != nil {
		base = scopeFn(base)
	}

	switch filter {
	case domainRepo.VocabularyFilterDue:
		base = base.Where("uv.next_review_date IS NULL OR uv.next_review_date <= CURRENT_TIMESTAMP")
	case domainRepo.VocabularyFilterDifficult:
		base = base.Where("(uv.is_difficult = ? OR uv.ease_factor < ?)", true, 2.3)
	case domainRepo.VocabularyFilterMastered:
		base = base.Where("uv.repetition_number >= 3 AND uv.interval_days >= 7")
	}

	q := strings.ToLower(strings.TrimSpace(search))
	if q != "" {
		like := "%" + q + "%"
		base = base.Where(
			"(LOWER(COALESCE(cbi.target_text, vi.english, '')) LIKE ? OR LOWER(COALESCE(cbi.prompt_text, vi.spanish, '')) LIKE ?)",
			like, like,
		)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var items []domainRepo.AdminStudentVocabularyItem
	if err := base.Select(`uv.id,
			COALESCE(NULLIF(uv.content_bank_item_id, ''), NULLIF(uv.vocabulary_item_id, ''), '') AS item_id,
			CASE WHEN uv.content_bank_item_id IS NOT NULL AND uv.content_bank_item_id <> '' THEN 'content_bank' ELSE 'vocabulary' END AS item_kind,
			COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') AS term,
			COALESCE(NULLIF(cbi.prompt_text, ''), NULLIF(vi.spanish, ''), '') AS translation,
			uv.times_seen,
			uv.times_correct,
			uv.ease_factor,
			uv.interval_days,
			uv.repetition_number,
			uv.is_difficult,
			uv.next_review_date,
			uv.last_reviewed_at`).
		Order("uv.is_difficult DESC, (uv.times_seen - uv.times_correct) DESC, uv.next_review_date ASC").
		Limit(limit).
		Offset(offset).
		Scan(&items).Error; err != nil {
		return nil, 0, err
	}

	now := time.Now().UTC()
	for i := range items {
		misses := items[i].TimesSeen - items[i].TimesCorrect
		items[i].FailRatePercent = roundedPercent(misses, items[i].TimesSeen)
		switch {
		case items[i].RepetitionNumber >= 3 && items[i].IntervalDays >= 7:
			items[i].Status = string(domainRepo.VocabularyFilterMastered)
		case items[i].IsDifficult || items[i].EaseFactor < 2.3:
			items[i].Status = string(domainRepo.VocabularyFilterDifficult)
		case items[i].NextReviewDate == nil || !items[i].NextReviewDate.After(now):
			items[i].Status = string(domainRepo.VocabularyFilterDue)
		default:
			items[i].Status = "learning"
		}
	}

	if items == nil {
		items = []domainRepo.AdminStudentVocabularyItem{}
	}
	return items, total, nil
}

// GetGlobalDiagnostics aggregates platform-wide SM-2 telemetry, critical terms, and at-risk students.
func (r *MySQLAdminDiagnosticsRepository) GetGlobalDiagnostics(ctx context.Context, criticalThreshold int) (*domainRepo.AdminGlobalDiagnostics, error) {
	if criticalThreshold < 10 || criticalThreshold > 90 {
		criticalThreshold = 40
	}

	courses, err := loadPublishedPlatformCourseOptions(ctx, r.db)
	if err != nil {
		return nil, err
	}
	publishedIDs := make([]string, 0, len(courses))
	for _, c := range courses {
		publishedIDs = append(publishedIDs, c.ID)
	}
	if len(publishedIDs) == 0 {
		return &domainRepo.AdminGlobalDiagnostics{
			CriticalThreshold: criticalThreshold,
			Courses:           courses,
			CriticalTerms:     []domainRepo.AdminGlobalCriticalTerm{},
			AtRiskStudents:    []domainRepo.AdminAtRiskStudent{},
		}, nil
	}

	var agg struct {
		StudentsTracked   int `gorm:"column:students_tracked"`
		TotalVocabRecords int `gorm:"column:total_vocab_records"`
		TotalDueReviews   int `gorm:"column:total_due_reviews"`
		TotalSeen         int `gorm:"column:total_seen"`
		TotalCorrect      int `gorm:"column:total_correct"`
	}
	if err := scopeVocabToCourses(publishedIDs)(
		r.db.WithContext(ctx).
			Table("user_vocabularies uv").
			Joins("INNER JOIN users u ON u.id = uv.user_id AND u.role = ?", entities.RoleStudent),
	).
		Select(`COUNT(DISTINCT uv.user_id) AS students_tracked,
			COUNT(*) AS total_vocab_records,
			COALESCE(SUM(CASE WHEN uv.next_review_date IS NULL OR uv.next_review_date <= CURRENT_TIMESTAMP THEN 1 ELSE 0 END), 0) AS total_due_reviews,
			COALESCE(SUM(uv.times_seen), 0) AS total_seen,
			COALESCE(SUM(uv.times_correct), 0) AS total_correct`).
		Scan(&agg).Error; err != nil {
		return nil, err
	}

	aggRows, err := queryAggregatedStumbles(ctx, r.db, stumblesAggOpts{
		CourseIDs:   publishedIDs,
		MinFailRate: criticalThreshold,
		Limit:       12,
	})
	if err != nil {
		return nil, err
	}

	criticalTerms := make([]domainRepo.AdminGlobalCriticalTerm, 0, len(aggRows))
	for _, rt := range aggRows {
		criticalTerms = append(criticalTerms, domainRepo.AdminGlobalCriticalTerm{
			ItemID:           rt.ItemID,
			ItemKind:         rt.ItemKind,
			Term:             rt.Term,
			Translation:      rt.Translation,
			AffectedStudents: rt.AffectedStudents,
			TotalAttempts:    rt.TotalAttempts,
			FailRatePercent:  rt.FailRate,
			AvgEaseFactor:    rt.AvgEaseFactor,
			CourseID:         rt.CourseID,
			CourseTitle:      rt.CourseTitle,
		})
	}

	var riskRows []struct {
		ID               string     `gorm:"column:id"`
		Name             string     `gorm:"column:name"`
		Email            string     `gorm:"column:email"`
		LearningLevel    string     `gorm:"column:learning_level"`
		DueCount         int        `gorm:"column:due_count"`
		TotalSeen        int        `gorm:"column:total_seen"`
		TotalCorrect     int        `gorm:"column:total_correct"`
		LastActivityDate *time.Time `gorm:"column:last_activity_date"`
	}
	if err := scopeVocabToCourses(publishedIDs)(
		r.db.WithContext(ctx).
			Table("users u").
			Joins("INNER JOIN user_vocabularies uv ON uv.user_id = u.id").
			Joins("LEFT JOIN user_learning_stats uls ON uls.user_id = u.id"),
	).
		Select(`u.id, u.name, u.email, u.learning_level,
			COALESCE(SUM(CASE WHEN uv.next_review_date IS NULL OR uv.next_review_date <= CURRENT_TIMESTAMP THEN 1 ELSE 0 END), 0) AS due_count,
			COALESCE(SUM(uv.times_seen), 0) AS total_seen,
			COALESCE(SUM(uv.times_correct), 0) AS total_correct,
			uls.last_activity_date`).
		Where("u.role = ? AND u.is_active = ?", entities.RoleStudent, true).
		Group("u.id, u.name, u.email, u.learning_level, uls.last_activity_date").
		Order("due_count DESC, u.name ASC").
		Limit(40).
		Scan(&riskRows).Error; err != nil {
		return nil, err
	}

	atRisk := make([]domainRepo.AdminAtRiskStudent, 0, 15)
	atRiskTotal := 0
	for _, rr := range riskRows {
		acc := roundedPercent(rr.TotalCorrect, rr.TotalSeen)
		if rr.DueCount < 3 && (rr.TotalSeen == 0 || acc >= 70) {
			continue
		}
		atRiskTotal++
		if len(atRisk) < 15 {
			atRisk = append(atRisk, domainRepo.AdminAtRiskStudent{
				ID:               rr.ID,
				Name:             rr.Name,
				Email:            rr.Email,
				LearningLevel:    rr.LearningLevel,
				DueCount:         rr.DueCount,
				TotalAttempts:    rr.TotalSeen,
				AccuracyPercent:  acc,
				LastActivityDate: rr.LastActivityDate,
			})
		}
	}

	return &domainRepo.AdminGlobalDiagnostics{
		StudentsTracked:     agg.StudentsTracked,
		TotalVocabRecords:   agg.TotalVocabRecords,
		TotalDueReviews:     agg.TotalDueReviews,
		AvgAccuracyPercent:  roundedPercent(agg.TotalCorrect, agg.TotalSeen),
		AtRiskStudentsCount: atRiskTotal,
		CriticalThreshold:   criticalThreshold,
		Courses:             courses,
		CriticalTerms:       criticalTerms,
		AtRiskStudents:      atRisk,
	}, nil
}

// ListGlobalStumbles returns platform-wide SM-2 critical terms filtered by published platform course, level, and threshold.
func (r *MySQLAdminDiagnosticsRepository) ListGlobalStumbles(
	ctx context.Context,
	filter domainRepo.GlobalStumblesFilter,
) (*domainRepo.GlobalStumblesResult, error) {
	courses, err := loadPublishedPlatformCourseOptions(ctx, r.db)
	if err != nil {
		return nil, err
	}

	var courseIDs []string
	publishedSet := make(map[string]struct{}, len(courses))
	for _, c := range courses {
		publishedSet[c.ID] = struct{}{}
		courseIDs = append(courseIDs, c.ID)
	}
	if clean := strings.TrimSpace(filter.CourseID); clean != "" {
		if _, ok := publishedSet[clean]; !ok {
			return &domainRepo.GlobalStumblesResult{
				Terms:   []domainRepo.AdminGlobalCriticalTerm{},
				Courses: courses,
				TargetCounts: domainRepo.GlobalStumbleTargetCounts{
					All:        0,
					Struggling: 0,
				},
				Threshold: filter.MinFailRate,
			}, nil
		}
		courseIDs = []string{clean}
	}
	if len(courseIDs) == 0 {
		return &domainRepo.GlobalStumblesResult{
			Terms:        []domainRepo.AdminGlobalCriticalTerm{},
			Courses:      courses,
			TargetCounts: domainRepo.GlobalStumbleTargetCounts{},
			Threshold:    filter.MinFailRate,
		}, nil
	}
	limit := filter.Limit
	if limit <= 0 || limit > 50 {
		limit = 24
	}

	rows, err := queryAggregatedStumbles(ctx, r.db, stumblesAggOpts{
		FilterActiveOnly: true,
		CourseIDs:        courseIDs,
		Level:            filter.Level,
		Search:           filter.Search,
		MinFailRate:      filter.MinFailRate,
		Limit:            limit,
	})
	if err != nil {
		return nil, err
	}

	terms := make([]domainRepo.AdminGlobalCriticalTerm, 0, len(rows))
	reinforceInputs := make([]notificationdispatch.ReinforceTermInput, 0, len(rows))
	for _, rt := range rows {
		terms = append(terms, domainRepo.AdminGlobalCriticalTerm{
			ItemID:           rt.ItemID,
			ItemKind:         rt.ItemKind,
			Term:             rt.Term,
			Translation:      rt.Translation,
			AffectedStudents: rt.AffectedStudents,
			TotalAttempts:    rt.TotalAttempts,
			FailRatePercent:  rt.FailRate,
			AvgEaseFactor:    rt.AvgEaseFactor,
			CourseID:         rt.CourseID,
			CourseTitle:      rt.CourseTitle,
		})
		reinforceInputs = append(reinforceInputs, notificationdispatch.ReinforceTermInput{
			ItemID:   rt.ItemID,
			ItemKind: rt.ItemKind,
			Term:     rt.Term,
		})
	}

	candidates, err := resolveGlobalCandidateStudents(ctx, r.db, filter.CourseID, filter.Level)
	if err != nil {
		return nil, err
	}
	struggling, err := findStrugglingStudentIDs(ctx, r.db, candidates, courseIDs, reinforceInputs)
	if err != nil {
		return nil, err
	}

	return &domainRepo.GlobalStumblesResult{
		Terms:   terms,
		Courses: courses,
		TargetCounts: domainRepo.GlobalStumbleTargetCounts{
			All:        len(candidates),
			Struggling: len(struggling),
		},
		Threshold: filter.MinFailRate,
	}, nil
}

func loadPublishedPlatformCourseOptions(ctx context.Context, db *gorm.DB) ([]domainRepo.GlobalStumbleCourseOption, error) {
	var courses []domainRepo.GlobalStumbleCourseOption
	err := db.WithContext(ctx).
		Table("courses c").
		Select("c.id, c.title").
		Where(
			"c.status = ? AND c.owner_type = ? AND EXISTS (SELECT 1 FROM lessons l WHERE l.course_id = c.id AND l.status = ?)",
			entities.ContentStatusPublished,
			entities.OwnerTypePlatform,
			entities.ContentStatusPublished,
		).
		Order("c.title ASC").
		Scan(&courses).Error
	if err != nil {
		return nil, err
	}
	if courses == nil {
		courses = []domainRepo.GlobalStumbleCourseOption{}
	}
	return courses, nil
}

func loadPublishedPlatformCourseIDs(ctx context.Context, db *gorm.DB) []string {
	courses, err := loadPublishedPlatformCourseOptions(ctx, db)
	if err != nil {
		return nil
	}
	ids := make([]string, 0, len(courses))
	for _, c := range courses {
		ids = append(ids, c.ID)
	}
	return ids
}

// ResolveGlobalReinforceTargets computes the active student IDs for global Admin/Moderator reinforcement.
func (r *MySQLAdminDiagnosticsRepository) ResolveGlobalReinforceTargets(
	ctx context.Context,
	courseID string,
	level string,
	target string,
	terms []notificationdispatch.ReinforceTermInput,
) ([]string, error) {
	var courseScope []string
	if clean := strings.TrimSpace(courseID); clean != "" {
		var exists int64
		if err := r.db.WithContext(ctx).
			Table("courses c").
			Where(
				"c.id = ? AND c.status = ? AND c.owner_type = ? AND EXISTS (SELECT 1 FROM lessons l WHERE l.course_id = c.id AND l.status = ?)",
				clean,
				entities.ContentStatusPublished,
				entities.OwnerTypePlatform,
				entities.ContentStatusPublished,
			).
			Limit(1).
			Count(&exists).Error; err != nil {
			return nil, err
		}
		if exists == 0 {
			return []string{}, nil
		}
		courseScope = []string{clean}
	} else {
		courseScope = loadPublishedPlatformCourseIDs(ctx, r.db)
	}

	candidates, err := resolveGlobalCandidateStudents(ctx, r.db, courseID, level)
	if err != nil || len(candidates) == 0 {
		return candidates, err
	}
	if strings.EqualFold(strings.TrimSpace(target), "all") {
		return candidates, nil
	}
	return findStrugglingStudentIDs(ctx, r.db, candidates, courseScope, terms)
}

func resolveGlobalCandidateStudents(ctx context.Context, db *gorm.DB, courseID, level string) ([]string, error) {
	q := db.WithContext(ctx).
		Table("users u").
		Where("u.role = ? AND u.is_active = ?", entities.RoleStudent, true)

	if lvl := strings.ToLower(strings.TrimSpace(level)); lvl != "" {
		q = q.Where("LOWER(u.learning_level) LIKE ?", "%"+lvl+"%")
	}
	if cid := strings.TrimSpace(courseID); cid != "" {
		likeCourse := "%" + cid + "%"
		q = q.Where(`(
			EXISTS (
				SELECT 1
				FROM user_vocabularies uv
				INNER JOIN lesson_items li ON (
					(uv.content_bank_item_id IS NOT NULL AND uv.content_bank_item_id <> '' AND li.content_bank_item_id = uv.content_bank_item_id)
					OR (uv.vocabulary_item_id IS NOT NULL AND uv.vocabulary_item_id <> '' AND li.vocabulary_item_id = uv.vocabulary_item_id)
				)
				INNER JOIN lessons l ON l.id = li.lesson_id
				WHERE uv.user_id = u.id AND l.course_id = ?
			)
			OR EXISTS (
				SELECT 1
				FROM classroom_enrollments ce
				INNER JOIN classrooms c ON c.id = ce.classroom_id
				WHERE ce.student_id = u.id AND (c.course_id = ? OR c.assigned_courses LIKE ?)
			)
		)`, cid, cid, likeCourse)
	}

	var ids []string
	if err := q.Pluck("u.id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}
