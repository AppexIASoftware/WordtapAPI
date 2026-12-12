package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

var (
	ErrOrderNotFound              = errors.New("order not found")
	ErrCourseAlreadyOwned         = errors.New("student already owns this course")
	ErrCourseNotPurchasableReal   = errors.New("course is not available for purchase")
	ErrBillingIdempotencyConflict = errors.New("idempotency key belongs to another item")
	ErrBillingStudentRequired     = errors.New("active student account is required")
)

type WebhookProcessResult struct {
	AlreadyProcessed bool
	OrderID          string
	Status           entities.PaymentStatus
}

type StudentSubscriptionDetail struct {
	Status            string     `json:"status"`
	CurrentPeriodEnd  *time.Time `json:"current_period_end,omitempty"`
	CancelAtPeriodEnd bool       `json:"cancel_at_period_end"`
}

type StudentEntitlementSummary struct {
	HasActiveSubscription bool     `json:"has_active_subscription"`
	Currency              string   `json:"currency"`
	CourseIDs             []string `json:"course_ids"`
	// CoursePrices maps an owned course to the amount actually charged in its
	// approved order (historical), so clients never show today's price to
	// someone who already bought at a different one. PEN cents.
	CoursePrices map[string]int             `json:"course_prices,omitempty"`
	Subscription *StudentSubscriptionDetail `json:"subscription,omitempty"`
}

type AdminMonetizationCourseRow struct {
	ID                         string              `json:"id"`
	Title                      string              `json:"title"`
	Level                      string              `json:"level"`
	Status                     string              `json:"status"`
	AccessTier                 entities.AccessTier `json:"access_tier"`
	PriceCents                 int                 `json:"price_cents"`
	Currency                   string              `json:"currency"`
	Sales                      int64               `json:"sales"`
	RevenueCents               int64               `json:"revenue_cents"`
	TeacherRevenueCents        int64               `json:"teacher_revenue_cents"`
	PlatformRevenueCents       int64               `json:"platform_revenue_cents"`
	PendingTeacherRevenueCents int64               `json:"pending_teacher_revenue_cents"`
	SettledTeacherRevenueCents int64               `json:"settled_teacher_revenue_cents"`
	AuthorID                   string              `json:"author_id"`
	AuthorName                 string              `json:"author_name"`
}

type MySQLBillingRepository struct{ db *gorm.DB }

func NewMySQLBillingRepository(db *gorm.DB) *MySQLBillingRepository {
	return &MySQLBillingRepository{db: db}
}

func (r *MySQLBillingRepository) HasActiveSubscription(ctx context.Context, userID string) (bool, error) {
	if userID == "" {
		return false, nil
	}
	now := time.Now().UTC()
	var count int64
	if err := r.db.WithContext(ctx).Model(&entities.UserEntitlement{}).
		Where("user_id = ? AND entitlement_type = ? AND is_active = ? AND starts_at <= ? AND (ends_at IS NULL OR ends_at > ?)",
			userID, entities.ProductTypeMonthlySubscription, true, now, now).
		Count(&count).Error; err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	err := r.db.WithContext(ctx).Model(&entities.Subscription{}).
		Where("user_id = ? AND status IN ? AND (current_period_end IS NULL OR current_period_end > ?)",
			userID, []string{"active", "trialing"}, now).
		Count(&count).Error
	return count > 0, err
}

func (r *MySQLBillingRepository) HasCourseEntitlement(ctx context.Context, userID, courseID string) (bool, error) {
	return hasCourseEntitlementTx(r.db.WithContext(ctx), userID, courseID, time.Now().UTC())
}

func hasCourseEntitlementTx(db *gorm.DB, userID, courseID string, now time.Time) (bool, error) {
	if userID == "" || courseID == "" {
		return false, nil
	}
	var count int64
	err := db.Model(&entities.UserEntitlement{}).
		Where("user_id = ? AND is_active = ? AND starts_at <= ? AND (ends_at IS NULL OR ends_at > ?) AND (course_id = ? OR product_id IN (SELECT id FROM products WHERE course_id = ?))",
			userID, true, now, now, courseID, courseID).
		Count(&count).Error
	return count > 0, err
}

func (r *MySQLBillingRepository) ListStudentEntitlements(ctx context.Context, userID string) (*StudentEntitlementSummary, error) {
	sub, err := r.HasActiveSubscription(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var ids []string
	if err := r.db.WithContext(ctx).
		Table("user_entitlements ue").
		Joins("LEFT JOIN products p ON p.id = ue.product_id").
		Where("ue.user_id = ? AND ue.is_active = ? AND ue.starts_at <= ? AND (ue.ends_at IS NULL OR ue.ends_at > ?) AND COALESCE(ue.course_id, p.course_id) IS NOT NULL",
			userID, true, now, now).
		Distinct().
		Pluck("COALESCE(ue.course_id, p.course_id)", &ids).Error; err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []string{}
	}
	// Historical charged amount per owned course (latest approved PEN order).
	coursePrices := make(map[string]int)
	type paidPriceRow struct {
		CourseID    string
		AmountCents int
	}
	var paidRows []paidPriceRow
	if err := r.db.WithContext(ctx).
		Table("user_entitlements ue").
		Select("COALESCE(ue.course_id, p.course_id) AS course_id, o.amount_cents AS amount_cents").
		Joins("LEFT JOIN products p ON p.id = ue.product_id").
		Joins("JOIN orders o ON o.id = ue.order_id").
		Where("ue.user_id = ? AND ue.is_active = ? AND ue.entitlement_type = ? AND ue.starts_at <= ? AND (ue.ends_at IS NULL OR ue.ends_at > ?) AND o.status = ? AND o.currency = ?",
			userID, true, entities.ProductTypeOneTimeCourse, now, now, entities.PaymentStatusApproved, entities.CurrencyPEN).
		Order("o.created_at DESC").
		Scan(&paidRows).Error; err != nil {
		return nil, err
	}
	for _, row := range paidRows {
		if row.CourseID == "" || row.AmountCents <= 0 {
			continue
		}
		if _, exists := coursePrices[row.CourseID]; !exists {
			coursePrices[row.CourseID] = row.AmountCents
		}
	}
	var subDetail *StudentSubscriptionDetail
	if sub {
		var latest entities.Subscription
		if qErr := r.db.WithContext(ctx).
			Where("user_id = ? AND status IN ?", userID, []string{"active", "trialing"}).
			Order("updated_at DESC").
			First(&latest).Error; qErr == nil {
			subDetail = &StudentSubscriptionDetail{
				Status:            latest.Status,
				CurrentPeriodEnd:  latest.CurrentPeriodEnd,
				CancelAtPeriodEnd: latest.CancelAtPeriodEnd,
			}
		}
	}
	return &StudentEntitlementSummary{
		HasActiveSubscription: sub,
		Currency:              entities.CurrencyPEN,
		CourseIDs:             ids,
		CoursePrices:          coursePrices,
		Subscription:          subDetail,
	}, nil
}

func (r *MySQLBillingRepository) CreateCourseOrder(ctx context.Context, userID, courseID, provider, idempotencyKey string) (*entities.Order, error) {
	p, ok := normalizeProvider(provider)
	if !ok {
		return nil, ErrOrderProviderMismatch
	}
	provider = p
	key := strings.TrimSpace(idempotencyKey)
	var out entities.Order
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockActiveStudent(tx, userID); err != nil {
			return err
		}
		var course entities.Course
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&course, "id = ?", courseID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrCourseNotPurchasableReal
			}
			return err
		}
		if course.OwnerType != entities.OwnerTypeTeacher || course.Status != entities.ContentStatusPublished || course.AccessTier != entities.AccessTierCourse || course.PriceCents <= 0 {
			return ErrCourseNotPurchasableReal
		}
		if key != "" {
			var existing entities.Order
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Product").Where("user_id = ? AND idempotency_key = ?", userID, key).First(&existing).Error
			if err == nil {
				if existing.Product == nil || existing.Product.CourseID == nil || *existing.Product.CourseID != courseID ||
					!strings.EqualFold(existing.Provider, provider) || existing.AmountCents != course.PriceCents {
					return ErrBillingIdempotencyConflict
				}
				out = existing
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		owned, err := hasCourseEntitlementTx(tx, userID, courseID, time.Now().UTC())
		if err != nil {
			return err
		}
		if owned {
			return ErrCourseAlreadyOwned
		}
		prod, err := findOrUpsertProductTx(tx, &course.ID, course.Title, entities.ProductTypeOneTimeCourse, provider, course.PriceCents, entities.CurrencyPEN, entities.AccessTierCourse)
		if err != nil {
			return err
		}
		splitPct := resolveTeacherSplitPctTx(tx)
		teacherCents := (course.PriceCents * splitPct) / 100
		platformCents := course.PriceCents - teacherCents
		out = newPendingOrder(userID, prod.ID, provider, course.PriceCents, entities.CurrencyPEN, key)
		out.TeacherSplitPct = splitPct
		out.TeacherAmountCents = teacherCents
		out.PlatformAmountCents = platformCents
		if err := tx.Create(&out).Error; err != nil {
			return err
		}
		out.Product = prod
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func resolveTeacherSplitPctTx(tx *gorm.DB) int {
	const defaultSplit = 70
	var setting entities.PlatformSetting
	if err := tx.Where("`key` = ?", "monetization_plans_config").First(&setting).Error; err != nil || strings.TrimSpace(setting.Value) == "" {
		return defaultSplit
	}
	var cfg struct {
		TeacherSplit int `json:"teacherSplit"`
	}
	if err := json.Unmarshal([]byte(setting.Value), &cfg); err != nil || cfg.TeacherSplit <= 0 || cfg.TeacherSplit > 100 {
		return defaultSplit
	}
	return cfg.TeacherSplit
}

func (r *MySQLBillingRepository) CreateSubscriptionOrder(ctx context.Context, userID, provider string, priceCents int, idempotencyKey string) (*entities.Order, error) {
	if priceCents < 100 {
		return nil, ErrCourseNotPurchasableReal
	}
	p, ok := normalizeProvider(provider)
	if !ok {
		return nil, ErrOrderProviderMismatch
	}
	provider = p
	currency := entities.CurrencyUSD
	key := strings.TrimSpace(idempotencyKey)
	var out entities.Order
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockActiveStudent(tx, userID); err != nil {
			return err
		}
		if key != "" {
			var existing entities.Order
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Product").Where("user_id = ? AND idempotency_key = ?", userID, key).First(&existing).Error
			if err == nil {
				if existing.Product == nil || existing.Product.ProductType != entities.ProductTypeMonthlySubscription ||
					!strings.EqualFold(existing.Provider, provider) || existing.AmountCents != priceCents || !strings.EqualFold(existing.Currency, currency) {
					return ErrBillingIdempotencyConflict
				}
				out = existing
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		prod, err := findOrUpsertProductTx(tx, nil, "Suscripción mensual WordTap", entities.ProductTypeMonthlySubscription, provider, priceCents, currency, entities.AccessTierSubscription)
		if err != nil {
			return err
		}
		out = newPendingOrder(userID, prod.ID, provider, priceCents, currency, key)
		return tx.Create(&out).Error
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}
