package repositories

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

var (
	ErrOrderProviderMismatch  = errors.New("webhook provider does not match order")
	ErrInvalidOrderTransition = errors.New("invalid order state transition")
)

func lockPaymentEventTx(tx *gorm.DB, providerEventID, orderID string, status entities.PaymentStatus) (entities.PaymentEvent, error, *WebhookProcessResult, error) {
	var existingEvt entities.PaymentEvent
	evtErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("provider_event_id = ?", providerEventID).
		First(&existingEvt).Error
	if evtErr == nil && existingEvt.ProcessedAt != nil {
		return existingEvt, evtErr, &WebhookProcessResult{
			AlreadyProcessed: true,
			OrderID:          orderID,
			Status:           status,
		}, nil
	}
	if evtErr != nil && !errors.Is(evtErr, gorm.ErrRecordNotFound) {
		return existingEvt, evtErr, nil, evtErr
	}
	return existingEvt, evtErr, nil, nil
}

func lockOrderForUpdateTx(tx *gorm.DB, orderID, checkoutID string) (*entities.Order, error) {
	var order entities.Order
	orderQuery := tx.Clauses(clause.Locking{Strength: "UPDATE"})
	switch {
	case strings.TrimSpace(orderID) != "":
		orderQuery = orderQuery.Where("id = ?", strings.TrimSpace(orderID))
	case strings.TrimSpace(checkoutID) != "":
		orderQuery = orderQuery.Where("provider_checkout_id = ?", strings.TrimSpace(checkoutID))
	default:
		return nil, ErrOrderNotFound
	}
	if err := orderQuery.First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	return &order, nil
}

func recordPaymentEventTx(tx *gorm.DB, existingEvt entities.PaymentEvent, evtErr error, provider, providerEventID, eventType, rawPayload string, now time.Time) error {
	if errors.Is(evtErr, gorm.ErrRecordNotFound) {
		payload := strings.TrimSpace(rawPayload)
		if payload == "" {
			payload = "{}"
		}
		evt := entities.PaymentEvent{
			ID:              uuid.NewString(),
			Provider:        provider,
			ProviderEventID: providerEventID,
			EventType:       eventType,
			Payload:         payload,
			ProcessedAt:     &now,
			CreatedAt:       now,
		}
		return tx.Create(&evt).Error
	}
	return tx.Model(&existingEvt).Update("processed_at", &now).Error
}

func approveOrderWithPeriodTx(tx *gorm.DB, order *entities.Order, prod *entities.Product, paymentID string, endsAt *time.Time, updateExistingEnd bool, now time.Time) error {
	wasApproved := order.Status == entities.PaymentStatusApproved
	updates := map[string]any{
		"status":     entities.PaymentStatusApproved,
		"paid_at":    &now,
		"updated_at": now,
	}
	if strings.TrimSpace(paymentID) != "" {
		pid := strings.TrimSpace(paymentID)
		updates["provider_payment_id"] = &pid
	}
	if err := tx.Model(order).Updates(updates).Error; err != nil {
		return err
	}
	order.Status = entities.PaymentStatusApproved
	if wasApproved {
		if updateExistingEnd && endsAt != nil {
			if err := tx.Model(&entities.UserEntitlement{}).
				Where("order_id = ? AND is_active = ?", order.ID, true).
				Update("ends_at", endsAt).Error; err != nil {
				return err
			}
			return tx.Model(&entities.User{}).
				Where("id = ? AND access_tier = ?", order.UserID, entities.AccessTierFree).
				Updates(map[string]any{"access_tier": entities.AccessTierSubscription, "updated_at": now}).Error
		}
		return nil
	}
	ent := entities.UserEntitlement{
		ID:              uuid.NewString(),
		UserID:          order.UserID,
		ProductID:       prod.ID,
		CourseID:        prod.CourseID,
		OrderID:         &order.ID,
		EntitlementType: prod.ProductType,
		StartsAt:        now,
		EndsAt:          endsAt,
		IsActive:        true,
		CreatedAt:       now,
	}
	if err := tx.Create(&ent).Error; err != nil {
		return err
	}
	if prod.ProductType == entities.ProductTypeMonthlySubscription {
		return tx.Model(&entities.User{}).
			Where("id = ? AND access_tier = ?", order.UserID, entities.AccessTierFree).
			Updates(map[string]any{"access_tier": entities.AccessTierSubscription, "updated_at": now}).Error
	}
	return nil
}

func applyOrderRevocationTx(tx *gorm.DB, order *entities.Order, prod *entities.Product, status entities.PaymentStatus, now time.Time) error {
	if err := tx.Model(order).Updates(map[string]any{
		"status":     status,
		"updated_at": now,
	}).Error; err != nil {
		return err
	}
	order.Status = status
	if err := tx.Model(&entities.UserEntitlement{}).
		Where("order_id = ? AND is_active = ?", order.ID, true).
		Update("is_active", false).Error; err != nil {
		return err
	}
	if prod.ProductType == entities.ProductTypeMonthlySubscription {
		if err := tx.Model(&entities.Subscription{}).
			Where("user_id = ? AND product_id = ? AND status IN ?", order.UserID, prod.ID, []string{"active", "trialing"}).
			Updates(map[string]any{"status": "cancelled", "cancelled_at": &now, "updated_at": now}).Error; err != nil {
			return err
		}
		var otherCount int64
		if err := tx.Model(&entities.UserEntitlement{}).
			Where("user_id = ? AND entitlement_type = ? AND is_active = ? AND starts_at <= ? AND (ends_at IS NULL OR ends_at > ?)",
				order.UserID, entities.ProductTypeMonthlySubscription, true, now, now).
			Count(&otherCount).Error; err != nil {
			return err
		}
		if otherCount == 0 {
			return tx.Model(&entities.User{}).
				Where("id = ? AND access_tier = ?", order.UserID, entities.AccessTierSubscription).
				Updates(map[string]any{"access_tier": entities.AccessTierFree, "updated_at": now}).Error
		}
	}
	return nil
}

func (r *MySQLBillingRepository) ListMonetizationOverviewCourses(ctx context.Context, instructorID string) ([]AdminMonetizationCourseRow, error) {
	rows := make([]AdminMonetizationCourseRow, 0)
	query := r.db.WithContext(ctx).
		Table("courses c").
		Select(`c.id, c.title, c.level, c.status, c.access_tier, c.price_cents, c.currency,
			COALESCE(c.created_by, '') AS author_id,
			COALESCE(u.name, '') AS author_name,
			COUNT(o.id) AS sales,
			COALESCE(SUM(o.amount_cents), 0) AS revenue_cents,
			COALESCE(SUM(o.teacher_amount_cents), 0) AS teacher_revenue_cents,
			COALESCE(SUM(o.platform_amount_cents), 0) AS platform_revenue_cents,
			COALESCE(SUM(CASE WHEN COALESCE(o.payout_status, 'pending') <> 'settled' THEN o.teacher_amount_cents ELSE 0 END), 0) AS pending_teacher_revenue_cents,
			COALESCE(SUM(CASE WHEN o.payout_status = 'settled' THEN o.teacher_amount_cents ELSE 0 END), 0) AS settled_teacher_revenue_cents`).
		Joins("LEFT JOIN users u ON u.id = c.created_by").
		Joins("LEFT JOIN products p ON p.course_id = c.id").
		Joins("LEFT JOIN orders o ON o.product_id = p.id AND o.status = ? AND o.provider = ?", entities.PaymentStatusApproved, "paypal").
		Where("c.owner_type = ?", entities.OwnerTypeTeacher).
		Group("c.id, c.title, c.level, c.status, c.access_tier, c.price_cents, c.currency, c.created_by, u.name").
		Order("revenue_cents DESC, c.created_at DESC")

	if strings.TrimSpace(instructorID) != "" {
		query = query.Where("c.created_by = ? AND c.status = ?", strings.TrimSpace(instructorID), entities.ContentStatusPublished)
	}
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		if strings.TrimSpace(rows[i].Currency) == "" {
			rows[i].Currency = entities.CurrencyPEN
		}
	}
	return rows, nil
}

func normalizeProvider(provider string) (string, bool) {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "" || p == "paypal" {
		return "paypal", true
	}
	return "", false
}

func lockActiveStudent(tx *gorm.DB, userID string) error {
	var user entities.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "role", "is_active").First(&user, "id = ?", userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrBillingStudentRequired
		}
		return err
	}
	if user.Role != entities.RoleStudent || !user.IsActive {
		return ErrBillingStudentRequired
	}
	return nil
}

func findOrUpsertProductTx(tx *gorm.DB, courseID *string, name string, pType entities.ProductType, provider string, priceCents int, currency string, tier entities.AccessTier) (*entities.Product, error) {
	var prod entities.Product
	query := tx.Where("product_type = ? AND provider = ?", pType, provider)
	if courseID != nil {
		query = query.Where("course_id = ?", *courseID)
	} else {
		query = query.Where("course_id IS NULL")
	}
	err := query.First(&prod).Error
	if err == nil {
		if prod.PriceCents != priceCents || prod.Currency != currency {
			if err := tx.Model(&prod).Updates(map[string]any{"price_cents": priceCents, "currency": currency}).Error; err != nil {
				return nil, err
			}
			prod.PriceCents = priceCents
			prod.Currency = currency
		}
		return &prod, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	prod = entities.Product{
		ID:          uuid.NewString(),
		CourseID:    courseID,
		Name:        name,
		ProductType: pType,
		Provider:    provider,
		PriceCents:  priceCents,
		Currency:    currency,
		AccessTier:  tier,
		IsActive:    true,
		CreatedAt:   time.Now().UTC(),
	}
	if err := tx.Create(&prod).Error; err != nil {
		return nil, err
	}
	return &prod, nil
}

func newPendingOrder(userID, productID, provider string, amountCents int, currency, idempotencyKey string) entities.Order {
	now := time.Now().UTC()
	var keyPtr *string
	if idempotencyKey != "" {
		k := idempotencyKey
		keyPtr = &k
	}
	return entities.Order{
		ID:             uuid.NewString(),
		UserID:         userID,
		ProductID:      productID,
		Provider:       provider,
		AmountCents:    amountCents,
		Currency:       currency,
		Status:         entities.PaymentStatusPending,
		PayoutStatus:   entities.PayoutStatusPending,
		IdempotencyKey: keyPtr,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
}
