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

func (r *MySQLTutorUsageRepository) GetUsageSummary(ctx context.Context, userID, dateUTC string) (entities.TutorDailyUsage, entities.TutorDailyUsage, error) {
	var userUsage entities.TutorDailyUsage
	if r == nil || r.db == nil {
		return userUsage, entities.TutorDailyUsage{UsageDate: dateUTC}, nil
	}
	if userID != "" {
		err := r.db.WithContext(ctx).
			Where("user_id = ? AND usage_date = ?", userID, dateUTC).
			First(&userUsage).Error
		if err != nil && err != gorm.ErrRecordNotFound {
			return userUsage, entities.TutorDailyUsage{}, err
		}
	}

	var globalUsage entities.TutorDailyUsage
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND usage_date = ?", globalUsageUserID, dateUTC).
		First(&globalUsage).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return userUsage, entities.TutorDailyUsage{}, err
	}
	globalUsage.UsageDate = dateUTC
	return userUsage, globalUsage, nil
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

// lockUserAndGlobalTx always locks the student row before __GLOBAL__ to prevent lock-order deadlocks.
func lockUserAndGlobalTx(tx *gorm.DB, userID, dateUTC string) (entities.TutorDailyUsage, entities.TutorDailyUsage, error) {
	usage, err := seedAndLockDailyUsageTx(tx, userID, dateUTC)
	if err != nil {
		return entities.TutorDailyUsage{}, entities.TutorDailyUsage{}, err
	}
	globalUsage, err := seedAndLockDailyUsageTx(tx, globalUsageUserID, dateUTC)
	if err != nil {
		return entities.TutorDailyUsage{}, entities.TutorDailyUsage{}, err
	}
	return usage, globalUsage, nil
}

func incrementUserAndGlobalTx(tx *gorm.DB, userID, dateUTC, col string, delta int) error {
	now := time.Now().UTC()
	if err := incrementUsageColumnTx(tx, userID, dateUTC, col, delta, now); err != nil {
		return err
	}
	return incrementUsageColumnTx(tx, globalUsageUserID, dateUTC, col, delta, now)
}

func (r *MySQLTutorUsageRepository) ReserveTurn(ctx context.Context, userID, dateUTC string, tier entities.TutorTierPolicy, policy entities.TutorPolicy) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		usage, globalUsage, err := lockUserAndGlobalTx(tx, userID, dateUTC)
		if err != nil {
			return err
		}

		checkTurns := policy.QuotaMode == entities.TutorQuotaModeTurns || policy.QuotaMode == entities.TutorQuotaModeBoth
		checkTokens := policy.QuotaMode == entities.TutorQuotaModeTokens || policy.QuotaMode == entities.TutorQuotaModeBoth

		if checkTurns && policy.GlobalDailyTurnsCap > 0 && globalUsage.TurnsUsed >= policy.GlobalDailyTurnsCap {
			return commands.ErrGlobalQuotaExhausted
		}
		if checkTokens && policy.GlobalDailyTokensCap > 0 && globalUsage.TokensUsed >= policy.GlobalDailyTokensCap {
			return commands.ErrGlobalQuotaExhausted
		}
		if checkTurns && usage.TurnsUsed >= tier.DailyTurnsLimit {
			return commands.ErrTierQuotaExhausted
		}
		if checkTokens && usage.TokensUsed >= tier.DailyTokensLimit {
			return commands.ErrTierQuotaExhausted
		}

		return incrementUserAndGlobalTx(tx, userID, dateUTC, "turns_used", 1)
	})
}

func (r *MySQLTutorUsageRepository) AddTokens(ctx context.Context, userID, dateUTC string, tokens int) error {
	if tokens <= 0 || userID == "" {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, _, err := lockUserAndGlobalTx(tx, userID, dateUTC); err != nil {
			return err
		}
		return incrementUserAndGlobalTx(tx, userID, dateUTC, "tokens_used", tokens)
	})
}

func (r *MySQLTutorUsageRepository) ReserveSpeech(ctx context.Context, userID, dateUTC string, tier entities.TutorTierPolicy, policy entities.TutorPolicy) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		usage, globalUsage, err := lockUserAndGlobalTx(tx, userID, dateUTC)
		if err != nil {
			return err
		}
		if policy.GlobalDailySpeechCap > 0 && globalUsage.SpeechUsed >= policy.GlobalDailySpeechCap {
			return commands.ErrGlobalQuotaExhausted
		}
		if usage.SpeechUsed >= tier.DailySpeechLimit {
			return commands.ErrTierQuotaExhausted
		}
		return incrementUserAndGlobalTx(tx, userID, dateUTC, "speech_used", 1)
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
