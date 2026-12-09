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

type PayPalActivateParams struct {
	UserID         string
	OrderID        string
	SubscriptionID string
	Status         string // "trialing" or "active"
	TrialDays      int
	PeriodEnd      *time.Time
	PaymentID      string
}

type PayPalWebhookSyncParams struct {
	ProviderEventID string
	EventType       string
	OrderID         string
	SubscriptionID  string
	PaymentID       string
	Status          entities.PaymentStatus
	SubStatus       string // "trialing", "active", "cancelled", "suspended", "expired"
	PeriodEnd       *time.Time
	RawPayload      string
}

type AdminBillingPaymentRow struct {
	ID                  string     `json:"id"`
	UserID              string     `json:"user_id"`
	UserName            string     `json:"user_name"`
	UserEmail           string     `json:"user_email"`
	ProductType         string     `json:"product_type"`
	ProductTitle        string     `json:"product_title"`
	CourseID            *string    `json:"course_id,omitempty"`
	TeacherID           string     `json:"teacher_id,omitempty"`
	TeacherName         string     `json:"teacher_name,omitempty"`
	Provider            string     `json:"provider"`
	ProviderCheckoutID  *string    `json:"provider_checkout_id,omitempty"`
	SubscriptionStatus  string     `json:"subscription_status,omitempty"`
	AmountCents         int        `json:"amount_cents"`
	TeacherSplitPct     int        `json:"teacher_split_pct,omitempty"`
	TeacherAmountCents  int        `json:"teacher_amount_cents,omitempty"`
	PlatformAmountCents int        `json:"platform_amount_cents,omitempty"`
	PayoutStatus        string     `json:"payout_status,omitempty"`
	SettledAt           *time.Time `json:"settled_at,omitempty"`
	PayoutReference     *string    `json:"payout_reference,omitempty"`
	Currency            string     `json:"currency"`
	Status              string     `json:"status"`
	Attempts            int        `json:"attempts,omitempty"`
	PaidAt              *time.Time `json:"paid_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
}

type AdminBillingPaymentsSummary struct {
	ActiveSubscriptions           int64                    `json:"active_subscriptions"`
	TrialingSubscriptions         int64                    `json:"trialing_subscriptions"`
	TotalApprovedPenCents         int64                    `json:"total_approved_pen_cents"`
	TotalApprovedTeacherPenCents  int64                    `json:"total_approved_teacher_pen_cents"`
	TotalPendingTeacherPenCents   int64                    `json:"total_pending_teacher_pen_cents"`
	TotalSettledTeacherPenCents   int64                    `json:"total_settled_teacher_pen_cents"`
	TotalApprovedPlatformPenCents int64                    `json:"total_approved_platform_pen_cents"`
	TotalApprovedUsdCents         int64                    `json:"total_approved_usd_cents"`
	Payments                      []AdminBillingPaymentRow `json:"payments"`
}

func (r *MySQLBillingRepository) HasUsedTrial(ctx context.Context, userID string) (bool, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return false, nil
	}
	var count int64
	if err := r.db.WithContext(ctx).Model(&entities.Subscription{}).
		Where("user_id = ?", userID).
		Count(&count).Error; err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	// Also block trial reuse after account deletion + re-registration with the same identity.
	return r.hasTrialGuardByIdentity(ctx, userID)
}

func (r *MySQLBillingRepository) AttachOrderCheckoutID(ctx context.Context, orderID, checkoutID string) error {
	oid := strings.TrimSpace(orderID)
	cid := strings.TrimSpace(checkoutID)
	if oid == "" || cid == "" {
		return nil
	}
	return r.db.WithContext(ctx).Model(&entities.Order{}).
		Where("id = ?", oid).
		Updates(map[string]any{"provider_checkout_id": &cid, "updated_at": time.Now().UTC()}).Error
}

func (r *MySQLBillingRepository) ActivatePayPalSubscription(ctx context.Context, params PayPalActivateParams) error {
	subID := strings.TrimSpace(params.SubscriptionID)
	if subID == "" {
		return ErrOrderNotFound
	}
	now := time.Now().UTC()
	subStatus := strings.ToLower(strings.TrimSpace(params.Status))
	if subStatus != "trialing" {
		subStatus = "active"
	}
	periodEnd := now.Add(30 * 24 * time.Hour)
	if params.PeriodEnd != nil && params.PeriodEnd.After(now) {
		periodEnd = params.PeriodEnd.UTC()
	} else if subStatus == "trialing" && params.TrialDays > 0 {
		periodEnd = now.Add(time.Duration(params.TrialDays) * 24 * time.Hour)
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		order, err := lockOrderForUpdateTx(tx, params.OrderID, subID)
		if err != nil {
			return err
		}
		if strings.TrimSpace(params.UserID) != "" && order.UserID != strings.TrimSpace(params.UserID) {
			return ErrOrderNotFound
		}
		if !strings.EqualFold(order.Provider, "paypal") {
			return ErrOrderProviderMismatch
		}
		if order.Status == entities.PaymentStatusRefunded || order.Status == entities.PaymentStatusCancelled {
			return ErrInvalidOrderTransition
		}

		var prod entities.Product
		if err := tx.First(&prod, "id = ?", order.ProductID).Error; err != nil {
			return err
		}
		if err := upsertPayPalSubscriptionTx(tx, order.UserID, prod.ID, subID, subStatus, now, periodEnd, false); err != nil {
			return err
		}
		if subStatus == "trialing" && order.AmountCents != 0 {
			if err := tx.Model(order).Updates(map[string]any{"amount_cents": 0, "updated_at": now}).Error; err != nil {
				return err
			}
			order.AmountCents = 0
		}
		return approveOrderWithPeriodTx(tx, order, &prod, params.PaymentID, &periodEnd, true, now)
	})
}

func (r *MySQLBillingRepository) ApprovePayPalCourseOrder(ctx context.Context, userID, paypalOrderID, customOrderID, captureID string) (*entities.Order, error) {
	ppOrderID := strings.TrimSpace(paypalOrderID)
	cid := strings.TrimSpace(customOrderID)
	if ppOrderID == "" && cid == "" {
		return nil, ErrOrderNotFound
	}
	now := time.Now().UTC()
	var approved *entities.Order
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		order, err := lockOrderForUpdateTx(tx, cid, ppOrderID)
		if err != nil {
			return err
		}
		if uid := strings.TrimSpace(userID); uid != "" && order.UserID != uid {
			return ErrBillingStudentRequired
		}
		if !strings.EqualFold(order.Provider, "paypal") {
			return ErrOrderProviderMismatch
		}
		if ppOrderID != "" && (order.ProviderCheckoutID == nil || strings.TrimSpace(*order.ProviderCheckoutID) == "") {
			if err := tx.Model(order).Updates(map[string]any{"provider_checkout_id": &ppOrderID, "updated_at": now}).Error; err != nil {
				return err
			}
			order.ProviderCheckoutID = &ppOrderID
		}
		var prod entities.Product
		if err := tx.First(&prod, "id = ?", order.ProductID).Error; err != nil {
			return err
		}
		if prod.ProductType != entities.ProductTypeOneTimeCourse {
			return ErrCourseNotPurchasableReal
		}
		if err := approveOrderWithPeriodTx(tx, order, &prod, strings.TrimSpace(captureID), nil, false, now); err != nil {
			return err
		}
		approved = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	return approved, nil
}

func (r *MySQLBillingRepository) SettleCourseOrders(ctx context.Context, adminUserID, teacherID, orderID, reference string) (int64, error) {
	adminID := strings.TrimSpace(adminUserID)
	tid := strings.TrimSpace(teacherID)
	oid := strings.TrimSpace(orderID)
	if adminID == "" || (tid == "" && oid == "") {
		return 0, ErrOrderNotFound
	}
	now := time.Now().UTC()
	var refPtr *string
	if cleanRef := strings.TrimSpace(reference); cleanRef != "" {
		if len(cleanRef) > 120 {
			cleanRef = cleanRef[:120]
		}
		refPtr = &cleanRef
	}

	var affected int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var targetIDs []string
		q := tx.Table("orders o").
			Joins("JOIN products p ON p.id = o.product_id").
			Joins("LEFT JOIN courses c ON c.id = p.course_id").
			Where("o.provider = ? AND o.status = ? AND p.product_type = ? AND o.payout_status <> ?",
				"paypal", entities.PaymentStatusApproved, entities.ProductTypeOneTimeCourse, entities.PayoutStatusSettled)
		if oid != "" {
			q = q.Where("o.id = ?", oid)
		} else {
			q = q.Where("c.created_by = ?", tid)
		}
		if err := q.Pluck("o.id", &targetIDs).Error; err != nil {
			return err
		}
		if len(targetIDs) == 0 {
			return nil
		}
		res := tx.Model(&entities.Order{}).
			Where("id IN ? AND payout_status <> ?", targetIDs, entities.PayoutStatusSettled).
			Updates(map[string]any{
				"payout_status":    entities.PayoutStatusSettled,
				"settled_at":       &now,
				"settled_by":       &adminID,
				"payout_reference": refPtr,
				"updated_at":       now,
			})
		if res.Error != nil {
			return res.Error
		}
		affected = res.RowsAffected
		return nil
	})
	return affected, err
}

func (r *MySQLBillingRepository) SyncPayPalSubscriptionWebhook(ctx context.Context, params PayPalWebhookSyncParams) (*WebhookProcessResult, error) {
	now := time.Now().UTC()
	var out WebhookProcessResult
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		existingEvt, evtErr, already, err := lockPaymentEventTx(tx, params.ProviderEventID, params.OrderID, params.Status)
		if err != nil {
			return err
		}
		if already != nil {
			out = *already
			return nil
		}

		order, err := lockOrderForUpdateTx(tx, params.OrderID, params.SubscriptionID)
		if err != nil {
			return err
		}
		if !strings.EqualFold(order.Provider, "paypal") {
			return ErrOrderProviderMismatch
		}

		var prod entities.Product
		if err := tx.First(&prod, "id = ?", order.ProductID).Error; err != nil {
			return err
		}

		periodEnd := now.Add(30 * 24 * time.Hour)
		if params.PeriodEnd != nil && params.PeriodEnd.After(now) {
			periodEnd = params.PeriodEnd.UTC()
		}

		switch params.Status {
		case entities.PaymentStatusApproved:
			var endsAt *time.Time
			updateExisting := false
			if prod.ProductType == entities.ProductTypeMonthlySubscription {
				endsAt = &periodEnd
				updateExisting = true
				if strings.TrimSpace(params.SubscriptionID) != "" {
					subStatus := params.SubStatus
					if subStatus == "" {
						subStatus = "active"
					}
					preserveTrial := !strings.EqualFold(params.EventType, "PAYMENT.SALE.COMPLETED")
					if err := upsertPayPalSubscriptionTx(tx, order.UserID, prod.ID, strings.TrimSpace(params.SubscriptionID), subStatus, now, periodEnd, preserveTrial); err != nil {
						return err
					}
				}
			}
			if err := approveOrderWithPeriodTx(tx, order, &prod, params.PaymentID, endsAt, updateExisting, now); err != nil {
				return err
			}
		case entities.PaymentStatusCancelled, entities.PaymentStatusRefunded, entities.PaymentStatusFailed:
			if err := applyOrderRevocationTx(tx, order, &prod, params.Status, now); err != nil {
				return err
			}
		}

		if err := recordPaymentEventTx(tx, existingEvt, evtErr, "paypal", params.ProviderEventID, params.EventType, params.RawPayload, now); err != nil {
			return err
		}

		out = WebhookProcessResult{
			AlreadyProcessed: false,
			OrderID:          order.ID,
			Status:           order.Status,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *MySQLBillingRepository) ListAdminBillingPayments(ctx context.Context, instructorID string, limit int) (*AdminBillingPaymentsSummary, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	out := &AdminBillingPaymentsSummary{
		Payments: make([]AdminBillingPaymentRow, 0),
	}
	scoped := strings.TrimSpace(instructorID) != ""
	if !scoped {
		if err := r.db.WithContext(ctx).Model(&entities.Subscription{}).Where("status = ?", "active").Count(&out.ActiveSubscriptions).Error; err != nil {
			return nil, err
		}
		if err := r.db.WithContext(ctx).Model(&entities.Subscription{}).Where("status = ?", "trialing").Count(&out.TrialingSubscriptions).Error; err != nil {
			return nil, err
		}
	}

	baseOrders := r.db.WithContext(ctx).
		Table("orders o").
		Joins("JOIN products p ON p.id = o.product_id").
		Joins("LEFT JOIN courses c ON c.id = p.course_id").
		Joins("LEFT JOIN subscriptions s ON s.provider_subscription_id = o.provider_checkout_id").
		Where("o.provider = ?", "paypal")
	if scoped {
		baseOrders = baseOrders.Where("c.created_by = ?", strings.TrimSpace(instructorID))
	}

	var totals struct {
		UsdCents          int64 `gorm:"column:usd_cents"`
		PenCents          int64 `gorm:"column:pen_cents"`
		TeacherPenCents   int64 `gorm:"column:teacher_pen_cents"`
		PendingTeacherPen int64 `gorm:"column:pending_teacher_pen"`
		SettledTeacherPen int64 `gorm:"column:settled_teacher_pen"`
		PlatformPenCents  int64 `gorm:"column:platform_pen_cents"`
	}
	if err := baseOrders.Session(&gorm.Session{}).
		Select(`COALESCE(SUM(CASE WHEN UPPER(o.currency) = 'USD' AND COALESCE(s.status, '') <> 'trialing' THEN o.amount_cents ELSE 0 END), 0) AS usd_cents,
			COALESCE(SUM(CASE WHEN UPPER(o.currency) <> 'USD' THEN o.amount_cents ELSE 0 END), 0) AS pen_cents,
			COALESCE(SUM(CASE WHEN UPPER(o.currency) <> 'USD' THEN o.teacher_amount_cents ELSE 0 END), 0) AS teacher_pen_cents,
			COALESCE(SUM(CASE WHEN UPPER(o.currency) <> 'USD' AND COALESCE(o.payout_status, 'pending') <> 'settled' THEN o.teacher_amount_cents ELSE 0 END), 0) AS pending_teacher_pen,
			COALESCE(SUM(CASE WHEN UPPER(o.currency) <> 'USD' AND o.payout_status = 'settled' THEN o.teacher_amount_cents ELSE 0 END), 0) AS settled_teacher_pen,
			COALESCE(SUM(CASE WHEN UPPER(o.currency) <> 'USD' THEN o.platform_amount_cents ELSE 0 END), 0) AS platform_pen_cents`).
		Where("o.status = ?", entities.PaymentStatusApproved).
		Scan(&totals).Error; err != nil {
		return nil, err
	}
	out.TotalApprovedUsdCents = totals.UsdCents
	out.TotalApprovedPenCents = totals.PenCents
	out.TotalApprovedTeacherPenCents = totals.TeacherPenCents
	out.TotalPendingTeacherPenCents = totals.PendingTeacherPen
	out.TotalSettledTeacherPenCents = totals.SettledTeacherPen
	out.TotalApprovedPlatformPenCents = totals.PlatformPenCents

	innerQuery := r.db.WithContext(ctx).
		Table("orders o").
		Select(`o.id, o.user_id, COALESCE(u.name, '') AS user_name, COALESCE(u.email, '') AS user_email,
			p.product_type, COALESCE(NULLIF(c.title, ''), p.name) AS product_title,
			p.course_id, COALESCE(c.created_by, '') AS teacher_id, COALESCE(t.name, '') AS teacher_name,
			o.provider, o.provider_checkout_id, COALESCE(s.status, '') AS subscription_status,
			o.amount_cents, o.teacher_split_pct, o.teacher_amount_cents, o.platform_amount_cents,
			COALESCE(NULLIF(o.payout_status, ''), 'pending') AS payout_status, o.settled_at, o.payout_reference,
			o.currency, o.status, o.paid_at, o.created_at,
			COUNT(*) OVER (PARTITION BY o.user_id, p.product_type, COALESCE(p.course_id, '')) AS attempts,
			ROW_NUMBER() OVER (
				PARTITION BY o.user_id, p.product_type, COALESCE(p.course_id, '')
				ORDER BY (
					CASE
						WHEN LOWER(COALESCE(s.status, '')) = 'active' AND o.status = 'approved' THEN 5
						WHEN LOWER(COALESCE(s.status, '')) = 'trialing' THEN 4
						WHEN o.status = 'approved' THEN 3
						WHEN o.status = 'pending' THEN 2
						WHEN o.status = 'failed' THEN 1
						ELSE 0
					END
				) DESC, o.created_at DESC
			) AS rn`).
		Joins("JOIN products p ON p.id = o.product_id").
		Joins("LEFT JOIN courses c ON c.id = p.course_id").
		Joins("LEFT JOIN users t ON t.id = c.created_by").
		Joins("LEFT JOIN subscriptions s ON s.provider_subscription_id = o.provider_checkout_id").
		Joins("LEFT JOIN users u ON u.id = o.user_id").
		Where("o.provider = ?", "paypal")
	if scoped {
		innerQuery = innerQuery.Where("c.created_by = ?", strings.TrimSpace(instructorID))
	}

	if err := r.db.WithContext(ctx).
		Table("(?) AS ranked", innerQuery).
		Select(`id, user_id, user_name, user_email, product_type, product_title,
			course_id, teacher_id, teacher_name,
			provider, provider_checkout_id, subscription_status,
			amount_cents, teacher_split_pct, teacher_amount_cents, platform_amount_cents,
			payout_status, settled_at, payout_reference,
			currency, status, paid_at, created_at, attempts`).
		Where("rn = 1").
		Order("created_at DESC").
		Limit(limit).
		Scan(&out.Payments).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func upsertPayPalSubscriptionTx(tx *gorm.DB, userID, productID, providerSubID, status string, now, periodEnd time.Time, preserveTrial bool) error {
	var sub entities.Subscription
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("provider_subscription_id = ?", providerSubID).
		First(&sub).Error
	if err == nil {
		nextStatus := status
		nextPeriodEnd := periodEnd
		if preserveTrial && sub.Status == "trialing" && sub.CurrentPeriodEnd != nil && sub.CurrentPeriodEnd.After(now) {
			nextStatus = "trialing"
			nextPeriodEnd = *sub.CurrentPeriodEnd
		}
		if err := tx.Model(&sub).Updates(map[string]any{
			"status":               nextStatus,
			"current_period_start": &now,
			"current_period_end":   &nextPeriodEnd,
			"updated_at":           now,
		}).Error; err != nil {
			return err
		}
		if nextStatus == "trialing" {
			return recordTrialGuardTx(tx, userID)
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	sub = entities.Subscription{
		ID:                     uuid.NewString(),
		UserID:                 userID,
		ProductID:              productID,
		ProviderSubscriptionID: providerSubID,
		Status:                 status,
		CurrentPeriodStart:     &now,
		CurrentPeriodEnd:       &periodEnd,
		CreatedAt:              now,
		UpdatedAt:              now,
	}
	if err := tx.Create(&sub).Error; err != nil {
		return err
	}
	if status == "trialing" {
		return recordTrialGuardTx(tx, userID)
	}
	return nil
}
