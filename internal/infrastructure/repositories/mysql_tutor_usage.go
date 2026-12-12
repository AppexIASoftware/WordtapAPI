package repositories

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

const globalUsageUserID = "__GLOBAL__"

// MySQLTutorUsageRepository persists daily Tutor AI quotas and resolves student entitlements.
type MySQLTutorUsageRepository struct {
	db *gorm.DB
}

func NewMySQLTutorUsageRepository(db *gorm.DB) *MySQLTutorUsageRepository {
	return &MySQLTutorUsageRepository{db: db}
}

func (r *MySQLTutorUsageRepository) ResolveStudentAccess(ctx context.Context, userID string) (entities.TutorAccessProfile, error) {
	var profile entities.TutorAccessProfile
	if r == nil || r.db == nil || userID == "" {
		return profile, nil
	}
	now := time.Now().UTC()

	// 1. Combined entitlement lookup (subscription + individual courses in one query).
	var entRows []struct {
		EntitlementType entities.ProductType
		CourseID        *string
	}
	if err := r.db.WithContext(ctx).
		Model(&entities.UserEntitlement{}).
		Select("entitlement_type, course_id").
		Where("user_id = ? AND is_active = ? AND starts_at <= ? AND (ends_at IS NULL OR ends_at > ?)",
			userID, true, now, now).
		Find(&entRows).Error; err != nil {
		return profile, err
	}
	for _, row := range entRows {
		if row.EntitlementType == entities.ProductTypeMonthlySubscription {
			profile.HasActiveSubscription = true
		}
		if row.EntitlementType == entities.ProductTypeOneTimeCourse || row.CourseID != nil {
			profile.HasPurchasedCourse = true
		}
	}

	// 2. Active/trialing PayPal subscription status.
	var activeSub entities.Subscription
	subErr := r.db.WithContext(ctx).
		Select("status").
		Where("user_id = ? AND status IN ? AND (current_period_end IS NULL OR current_period_end > ?)",
			userID, []string{"active", "trialing"}, now).
		Order("updated_at DESC").
		First(&activeSub).Error
	if subErr == nil {
		profile.HasActiveSubscription = true
		profile.IsTrialing = activeSub.Status == "trialing"
	} else if subErr != gorm.ErrRecordNotFound {
		return profile, subErr
	}

	// 3. Active teacher classroom membership (ready for classroom-enrolled & classroom-purchased courses).
	var classroomCount int64
	if err := r.db.WithContext(ctx).
		Table("classroom_enrollments ce").
		Joins("JOIN classrooms c ON c.id = ce.classroom_id").
		Where("ce.student_id = ? AND c.is_active = ?", userID, true).
		Limit(1).
		Count(&classroomCount).Error; err != nil {
		return profile, err
	}
	if classroomCount > 0 {
		profile.HasActiveClassroom = true
	}

	return profile, nil
}

func (r *MySQLTutorUsageRepository) GetStudentTurnsUsed(ctx context.Context, userID, dateUTC string) (int, error) {
	if r == nil || r.db == nil || userID == "" {
		return 0, nil
	}
	var usage entities.TutorDailyUsage
	err := r.db.WithContext(ctx).
		Select("turns_used").
		Where("user_id = ? AND usage_date = ?", userID, dateUTC).
		Take(&usage).Error
	if err == gorm.ErrRecordNotFound {
		return 0, nil
	}
	return usage.TurnsUsed, err
}

func seedAndLockDailyUsageTx(tx *gorm.DB, userID, dateUTC string) (entities.TutorDailyUsage, error) {
	seed := entities.TutorDailyUsage{
		UserID:    userID,
		UsageDate: dateUTC,
		UpdatedAt: time.Now().UTC(),
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
		return entities.TutorDailyUsage{}, err
	}
	var usage entities.TutorDailyUsage
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND usage_date = ?", userID, dateUTC).
		First(&usage).Error; err != nil {
		return entities.TutorDailyUsage{}, err
	}
	return usage, nil
}

func incrementUsageColumnTx(tx *gorm.DB, userID, dateUTC, col string, delta int, now time.Time) error {
	return tx.Model(&entities.TutorDailyUsage{}).
		Where("user_id = ? AND usage_date = ?", userID, dateUTC).
		Updates(map[string]any{
			col:          gorm.Expr(col+" + ?", delta),
			"updated_at": now,
		}).Error
}

// seedGlobalUsageTx creates the shared __GLOBAL__ row without locking it; the cap is
// enforced by conditional atomic updates so concurrent turns are not serialized behind a row lock.
func seedGlobalUsageTx(tx *gorm.DB, dateUTC string) error {
	seed := entities.TutorDailyUsage{
		UserID:    globalUsageUserID,
		UsageDate: dateUTC,
		UpdatedAt: time.Now().UTC(),
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error
}

// tryIncrementGlobalTx atomically increments the global counter only while it is below cap
// (cap <= 0 means unlimited). It reports false when the cap is already reached.
func tryIncrementGlobalTx(tx *gorm.DB, dateUTC, col string, cap int) (bool, error) {
	query := tx.Model(&entities.TutorDailyUsage{}).
		Where("user_id = ? AND usage_date = ?", globalUsageUserID, dateUTC)
	if cap > 0 {
		query = query.Where(col+" < ?", cap)
	}
	result := query.Updates(map[string]any{
		col:          gorm.Expr(col + " + 1"),
		"updated_at": time.Now().UTC(),
	})
	return result.RowsAffected > 0, result.Error
}

func (r *MySQLTutorUsageRepository) ReserveTurn(ctx context.Context, userID, dateUTC string, tier entities.TutorTierPolicy, policy entities.TutorPolicy) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		usage, err := seedAndLockDailyUsageTx(tx, userID, dateUTC)
		if err != nil {
			return err
		}
		if usage.TurnsUsed >= tier.DailyTurnsLimit {
			return commands.ErrTierQuotaExhausted
		}
		if err := seedGlobalUsageTx(tx, dateUTC); err != nil {
			return err
		}
		withinCap, err := tryIncrementGlobalTx(tx, dateUTC, "turns_used", policy.GlobalDailyTurnsCap)
		if err != nil {
			return err
		}
		if !withinCap {
			return commands.ErrGlobalQuotaExhausted
		}
		return incrementUsageColumnTx(tx, userID, dateUTC, "turns_used", 1, time.Now().UTC())
	})
}

// ReleaseTurn refunds one reserved turn from both the student and global counters.
func (r *MySQLTutorUsageRepository) ReleaseTurn(ctx context.Context, userID, dateUTC string) error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		for _, id := range []string{userID, globalUsageUserID} {
			if err := tx.Model(&entities.TutorDailyUsage{}).
				Where("user_id = ? AND usage_date = ?", id, dateUTC).
				Updates(map[string]any{
					"turns_used": gorm.Expr("GREATEST(turns_used - 1, 0)"),
					"updated_at": now,
				}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *MySQLTutorUsageRepository) ReserveSpeech(ctx context.Context, userID, dateUTC string, tier entities.TutorTierPolicy, policy entities.TutorPolicy) error {
	// Speech has no per-user limit: only the shared global cap is enforced, so the
	// student's row is not touched (its speech_used counter was write-only).
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if !tier.CloudVoiceEnabled {
			return commands.ErrTTSNativeOnly
		}
		if err := seedGlobalUsageTx(tx, dateUTC); err != nil {
			return err
		}
		withinCap, err := tryIncrementGlobalTx(tx, dateUTC, "speech_used", policy.GlobalDailySpeechCap)
		if err != nil {
			return err
		}
		if !withinCap {
			return commands.ErrGlobalQuotaExhausted
		}
		return nil
	})
}

func (r *MySQLTutorUsageRepository) ReserveImprovement(ctx context.Context, userID, dateUTC string, limit int) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		usage, err := seedAndLockDailyUsageTx(tx, userID, dateUTC)
		if err != nil {
			return err
		}
		if usage.ImprovementsUsed >= limit {
			return commands.ErrTierQuotaExhausted
		}
		return incrementUsageColumnTx(tx, userID, dateUTC, "improvements_used", 1, time.Now().UTC())
	})
}

// PruneUsageBefore removes daily usage rows older than cutoffDateUTC (YYYY-MM-DD) for table hygiene.
func (r *MySQLTutorUsageRepository) PruneUsageBefore(ctx context.Context, cutoffDateUTC string) (int64, error) {
	if r == nil || r.db == nil || cutoffDateUTC == "" {
		return 0, nil
	}
	res := r.db.WithContext(ctx).
		Where("usage_date < ?", cutoffDateUTC).
		Delete(&entities.TutorDailyUsage{})
	return res.RowsAffected, res.Error
}
