package repositories

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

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

// ListStudentVocabulary returns a filtered and paginated slice of SM-2 vocabulary tracked for a student.
func (r *MySQLAdminDiagnosticsRepository) ListStudentVocabulary(
	ctx context.Context,
	studentID string,
	filter domainRepo.VocabularyFilterType,
	search string,
	limit, offset int,
) ([]domainRepo.AdminStudentVocabularyItem, int64, error) {
	var exists int64
	if err := r.db.WithContext(ctx).Table("users").
		Where("id = ? AND role = ?", studentID, entities.RoleStudent).
		Limit(1).Count(&exists).Error; err != nil {
		return nil, 0, err
	}
	if exists == 0 {
		return nil, 0, domainRepo.ErrStudentNotFound
	}

	if limit <= 0 || limit > 100 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}

	base := r.db.WithContext(ctx).
		Table("user_vocabularies uv").
		Joins("LEFT JOIN content_bank_items cbi ON cbi.id = uv.content_bank_item_id").
		Joins("LEFT JOIN vocabulary_items vi ON vi.id = uv.vocabulary_item_id").
		Where("uv.user_id = ? AND COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') <> ''", studentID)

	switch filter {
	case domainRepo.VocabularyFilterDue:
		base = base.Where("uv.next_review_date IS NULL OR uv.next_review_date <= CURRENT_TIMESTAMP")
	case domainRepo.VocabularyFilterDifficult:
		base = base.Where("(uv.is_difficult = ? OR uv.ease_factor < ? OR uv.times_seen > uv.times_correct)", true, 2.3)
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
		case items[i].IsDifficult || items[i].EaseFactor < 2.3 || misses > 0:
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

	var agg struct {
		StudentsTracked   int `gorm:"column:students_tracked"`
		TotalVocabRecords int `gorm:"column:total_vocab_records"`
		TotalDueReviews   int `gorm:"column:total_due_reviews"`
		TotalSeen         int `gorm:"column:total_seen"`
		TotalCorrect      int `gorm:"column:total_correct"`
	}
	if err := r.db.WithContext(ctx).
		Table("user_vocabularies uv").
		Joins("INNER JOIN users u ON u.id = uv.user_id AND u.role = ?", entities.RoleStudent).
		Select(`COUNT(DISTINCT uv.user_id) AS students_tracked,
			COUNT(*) AS total_vocab_records,
			COALESCE(SUM(CASE WHEN uv.next_review_date IS NULL OR uv.next_review_date <= CURRENT_TIMESTAMP THEN 1 ELSE 0 END), 0) AS total_due_reviews,
			COALESCE(SUM(uv.times_seen), 0) AS total_seen,
			COALESCE(SUM(uv.times_correct), 0) AS total_correct`).
		Scan(&agg).Error; err != nil {
		return nil, err
	}

	var rawTerms []struct {
		ItemID           string  `gorm:"column:item_id"`
		ItemKind         string  `gorm:"column:item_kind"`
		Term             string  `gorm:"column:term"`
		Translation      string  `gorm:"column:translation"`
		AffectedStudents int     `gorm:"column:affected_students"`
		TotalAttempts    int     `gorm:"column:total_attempts"`
		TotalCorrect     int     `gorm:"column:total_correct"`
		AvgEaseFactor    float64 `gorm:"column:avg_ease_factor"`
	}
	if err := r.db.WithContext(ctx).
		Table("user_vocabularies uv").
		Joins("INNER JOIN users u ON u.id = uv.user_id AND u.role = ?", entities.RoleStudent).
		Joins("LEFT JOIN content_bank_items cbi ON cbi.id = uv.content_bank_item_id").
		Joins("LEFT JOIN vocabulary_items vi ON vi.id = uv.vocabulary_item_id").
		Select(`COALESCE(NULLIF(uv.content_bank_item_id, ''), NULLIF(uv.vocabulary_item_id, ''), '') AS item_id,
			CASE WHEN uv.content_bank_item_id IS NOT NULL AND uv.content_bank_item_id <> '' THEN 'content_bank' ELSE 'vocabulary' END AS item_kind,
			COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') AS term,
			COALESCE(NULLIF(cbi.prompt_text, ''), NULLIF(vi.spanish, ''), '') AS translation,
			COUNT(DISTINCT uv.user_id) AS affected_students,
			COALESCE(SUM(uv.times_seen), 0) AS total_attempts,
			COALESCE(SUM(uv.times_correct), 0) AS total_correct,
			COALESCE(AVG(uv.ease_factor), 2.50) AS avg_ease_factor`).
		Where("uv.times_seen > 0 AND COALESCE(NULLIF(cbi.target_text, ''), NULLIF(vi.english, ''), '') <> ''").
		Group("item_id, item_kind, term, translation").
		Having("SUM(uv.times_seen) > SUM(uv.times_correct)").
		Order("(SUM(uv.times_seen) - SUM(uv.times_correct)) DESC, COUNT(DISTINCT uv.user_id) DESC").
		Limit(30).
		Scan(&rawTerms).Error; err != nil {
		return nil, err
	}

	criticalTerms := make([]domainRepo.AdminGlobalCriticalTerm, 0, 12)
	for _, rt := range rawTerms {
		failRate := roundedPercent(rt.TotalAttempts-rt.TotalCorrect, rt.TotalAttempts)
		if failRate < criticalThreshold {
			continue
		}
		criticalTerms = append(criticalTerms, domainRepo.AdminGlobalCriticalTerm{
			ItemID:           rt.ItemID,
			ItemKind:         rt.ItemKind,
			Term:             rt.Term,
			Translation:      rt.Translation,
			AffectedStudents: rt.AffectedStudents,
			TotalAttempts:    rt.TotalAttempts,
			FailRatePercent:  failRate,
			AvgEaseFactor:    rt.AvgEaseFactor,
		})
		if len(criticalTerms) >= 12 {
			break
		}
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
	if err := r.db.WithContext(ctx).
		Table("users u").
		Joins("INNER JOIN user_vocabularies uv ON uv.user_id = u.id").
		Joins("LEFT JOIN user_learning_stats uls ON uls.user_id = u.id").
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
		CriticalTerms:       criticalTerms,
		AtRiskStudents:      atRisk,
	}, nil
}
