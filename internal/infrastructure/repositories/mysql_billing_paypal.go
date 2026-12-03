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
	ID                 string     `json:"id"`
	UserID             string     `json:"user_id"`
	UserName           string     `json:"user_name"`
	UserEmail          string     `json:"user_email"`
	ProductType        string     `json:"product_type"`
	ProductTitle       string     `json:"product_title"`
	Provider           string     `json:"provider"`
	ProviderCheckoutID *string    `json:"provider_checkout_id,omitempty"`
	AmountCents        int        `json:"amount_cents"`
	Currency           string     `json:"currency"`
	Status             string     `json:"status"`
	PaidAt             *time.Time `json:"paid_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
}

type AdminBillingPaymentsSummary struct {
	ActiveSubscriptions   int64                    `json:"active_subscriptions"`
	TrialingSubscriptions int64                    `json:"trialing_subscriptions"`
	TotalApprovedPenCents int64                    `json:"total_approved_pen_cents"`
	TotalApprovedUsdCents int64                    `json:"total_approved_usd_cents"`
	Payments              []AdminBillingPaymentRow `json:"payments"`
}

func (r *MySQLBillingRepository) HasUsedTrial(ctx context.Context, userID string) (bool, error) {
	if strings.TrimSpace(userID) == "" {
		return false, nil
	}
	var count int64
	err := r.db.WithContext(ctx).Model(&entities.Subscription{}).
		Where("user_id = ?", strings.TrimSpace(userID)).
		Count(&count).Error
	return count > 0, err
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
		if err := upsertPayPalSubscriptionTx(tx, order.UserID, prod.ID, subID, subStatus, now, periodEnd); err != nil {
			return err
		}
		return approveOrderWithPeriodTx(tx, order, &prod, params.PaymentID, &periodEnd, true, now)
	})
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
			if strings.TrimSpace(params.SubscriptionID) != "" {
				subStatus := params.SubStatus
				if subStatus == "" {
					subStatus = "active"
				}
				if err := upsertPayPalSubscriptionTx(tx, order.UserID, prod.ID, strings.TrimSpace(params.SubscriptionID), subStatus, now, periodEnd); err != nil {
					return err
				}
			}
			if err := approveOrderWithPeriodTx(tx, order, &prod, params.PaymentID, &periodEnd, true, now); err != nil {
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

	q := r.db.WithContext(ctx).
		Table("orders o").
		Select(`o.id, o.user_id, COALESCE(u.name, '') AS user_name, COALESCE(u.email, '') AS user_email,
			p.product_type, COALESCE(NULLIF(c.title, ''), p.name) AS product_title,
			o.provider, o.provider_checkout_id, o.amount_cents, o.currency, o.status, o.paid_at, o.created_at`).
		Joins("JOIN products p ON p.id = o.product_id").
		Joins("LEFT JOIN courses c ON c.id = p.course_id").
		Joins("LEFT JOIN users u ON u.id = o.user_id").
		Order("o.created_at DESC").
		Limit(limit)
	if scoped {
		q = q.Where("c.created_by = ?", strings.TrimSpace(instructorID))
	}
	if err := q.Scan(&out.Payments).Error; err != nil {
		return nil, err
	}

	for _, row := range out.Payments {
		if row.Status != string(entities.PaymentStatusApproved) {
			continue
		}
		if strings.EqualFold(row.Currency, entities.CurrencyUSD) {
			out.TotalApprovedUsdCents += int64(row.AmountCents)
		} else {
			out.TotalApprovedPenCents += int64(row.AmountCents)
		}
	}
	return out, nil
}

func upsertPayPalSubscriptionTx(tx *gorm.DB, userID, productID, providerSubID, status string, now, periodEnd time.Time) error {
	var sub entities.Subscription
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("provider_subscription_id = ?", providerSubID).
		First(&sub).Error
	if err == nil {
		return tx.Model(&sub).Updates(map[string]any{
			"status":               status,
			"current_period_start": &now,
			"current_period_end":   &periodEnd,
			"updated_at":           now,
		}).Error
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
	return tx.Create(&sub).Error
}
