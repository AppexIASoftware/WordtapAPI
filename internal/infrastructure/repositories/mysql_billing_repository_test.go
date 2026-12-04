package repositories

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

func TestMySQLBillingRepository_EntitlementsAndSubscriptions(t *testing.T) {
	t.Run("HasActiveSubscription checks unexpired user_entitlements/subscriptions and never users.access_tier", func(t *testing.T) {
		state := &mockDBState{
			onQuery: func(q string, _ []driver.Value) (queryResponse, bool) {
				if strings.Contains(q, "`users`") {
					t.Fatalf("HasActiveSubscription must not trust users.access_tier lifetime column: %s", q)
				}
				if strings.Contains(q, "`user_entitlements`") {
					return queryResponse{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, true
				}
				if strings.Contains(q, "`subscriptions`") {
					return queryResponse{columns: []string{"count"}, rows: [][]driver.Value{{int64(1)}}}, true
				}
				return queryResponse{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, true
			},
		}
		repo := NewMySQLBillingRepository(newLockingTestGormDB(t, state))
		ok, err := repo.HasActiveSubscription(context.Background(), "sub-user-1")
		if err != nil || !ok {
			t.Fatalf("expected active subscription=true, err=%v", err)
		}
	})

	t.Run("HasCourseEntitlement checks active user_entitlements", func(t *testing.T) {
		state := &mockDBState{
			onQuery: func(q string, _ []driver.Value) (queryResponse, bool) {
				if strings.Contains(q, "`user_entitlements`") {
					return queryResponse{columns: []string{"count"}, rows: [][]driver.Value{{int64(1)}}}, true
				}
				return queryResponse{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, true
			},
		}
		repo := NewMySQLBillingRepository(newLockingTestGormDB(t, state))
		ok, err := repo.HasCourseEntitlement(context.Background(), "stu-1", "course-1")
		if err != nil || !ok {
			t.Fatalf("expected course entitlement=true, err=%v", err)
		}
	})
}

func TestMySQLBillingRepository_CreateCourseOrderAndPayPalWebhooks(t *testing.T) {
	now := time.Now().UTC()

	t.Run("CreateCourseOrder rejects non-PayPal provider and locks student & course FOR UPDATE for PayPal", func(t *testing.T) {
		repoBad := NewMySQLBillingRepository(newLockingTestGormDB(t, &mockDBState{}))
		if _, err := repoBad.CreateCourseOrder(context.Background(), "stu-1", "crs-1", "stripe", "idem-bad"); !errors.Is(err, ErrOrderProviderMismatch) {
			t.Fatalf("expected ErrOrderProviderMismatch for stripe, got %v", err)
		}

		state := &mockDBState{
			onQuery: func(q string, _ []driver.Value) (queryResponse, bool) {
				switch {
				case strings.Contains(q, "`users`"):
					return queryResponse{columns: []string{"id", "role", "is_active"}, rows: [][]driver.Value{{"stu-1", "student", true}}}, true
				case strings.Contains(q, "`courses`"):
					return queryResponse{
						columns: []string{"id", "owner_type", "status", "access_tier", "price_cents", "currency", "title"},
						rows:    [][]driver.Value{{"crs-1", "teacher", "published", "course", int64(2990), "PEN", "Curso Soles"}},
					}, true
				case strings.Contains(strings.ToLower(q), "count(*)"):
					return queryResponse{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, true
				case strings.Contains(q, "`products`"):
					return queryResponse{
						columns: []string{"id", "course_id", "price_cents", "currency", "product_type"},
						rows:    [][]driver.Value{{"prod-1", "crs-1", int64(2990), "PEN", "one_time_course"}},
					}, true
				}
				return queryResponse{}, false
			},
		}
		repo := NewMySQLBillingRepository(newLockingTestGormDB(t, state))
		order, err := repo.CreateCourseOrder(context.Background(), "stu-1", "crs-1", "paypal", "idem-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if order.Currency != entities.CurrencyPEN || order.AmountCents != 2990 || order.Provider != "paypal" {
			t.Fatalf("expected 2990 PEN order via paypal, got %+v", order)
		}
		if order.TeacherSplitPct != 70 || order.TeacherAmountCents != 2093 || order.PlatformAmountCents != 897 {
			t.Fatalf("expected 70/30 split snapshot (2093/897), got %+v", order)
		}
		if !hasQueryContaining(state.queries, "FOR UPDATE") || !hasPrefixEvent(state.events, "COMMIT") {
			t.Fatalf("expected FOR UPDATE and COMMIT, events=%v", state.events)
		}
	})

	t.Run("SyncPayPalSubscriptionWebhook enforces provider, idempotency, and grants subscription entitlement", func(t *testing.T) {
		crossProvState := &mockDBState{
			onQuery: func(q string, _ []driver.Value) (queryResponse, bool) {
				if strings.Contains(q, "`orders`") {
					return queryResponse{
						columns: []string{"id", "user_id", "product_id", "provider", "amount_cents", "currency", "status"},
						rows:    [][]driver.Value{{"ord-1", "stu-1", "prod-1", "mercadopago", int64(797), "USD", "pending"}},
					}, true
				}
				return queryResponse{}, false
			},
		}
		if _, err := NewMySQLBillingRepository(newLockingTestGormDB(t, crossProvState)).SyncPayPalSubscriptionWebhook(context.Background(), PayPalWebhookSyncParams{
			ProviderEventID: "WH-CROSS-1",
			EventType:       "BILLING.SUBSCRIPTION.ACTIVATED",
			OrderID:         "ord-1",
			SubscriptionID:  "I-PP-1",
			Status:          entities.PaymentStatusApproved,
			SubStatus:       "active",
		}); !errors.Is(err, ErrOrderProviderMismatch) {
			t.Fatalf("expected ErrOrderProviderMismatch, got %v", err)
		}

		dupState := &mockDBState{
			onQuery: func(q string, _ []driver.Value) (queryResponse, bool) {
				if strings.Contains(q, "`payment_events`") {
					return queryResponse{columns: []string{"id", "provider_event_id", "processed_at"}, rows: [][]driver.Value{{"pe-1", "WH-DUP-1", now}}}, true
				}
				return queryResponse{}, false
			},
		}
		dupRes, err := NewMySQLBillingRepository(newLockingTestGormDB(t, dupState)).SyncPayPalSubscriptionWebhook(context.Background(), PayPalWebhookSyncParams{
			ProviderEventID: "WH-DUP-1",
			EventType:       "BILLING.SUBSCRIPTION.ACTIVATED",
			OrderID:         "ord-1",
			SubscriptionID:  "I-PP-1",
			Status:          entities.PaymentStatusApproved,
			SubStatus:       "active",
		})
		if err != nil || !dupRes.AlreadyProcessed {
			t.Fatalf("expected idempotent AlreadyProcessed=true, got %+v err=%v", dupRes, err)
		}

		state := &mockDBState{
			onQuery: func(q string, _ []driver.Value) (queryResponse, bool) {
				switch {
				case strings.Contains(q, "`orders`"):
					return queryResponse{
						columns: []string{"id", "user_id", "product_id", "provider", "amount_cents", "currency", "status"},
						rows:    [][]driver.Value{{"ord-sub", "stu-1", "prod-sub", "paypal", int64(797), "USD", "pending"}},
					}, true
				case strings.Contains(q, "`products`"):
					return queryResponse{
						columns: []string{"id", "course_id", "product_type"},
						rows:    [][]driver.Value{{"prod-sub", nil, "monthly_subscription"}},
					}, true
				}
				return queryResponse{}, false
			},
		}
		res, err := NewMySQLBillingRepository(newLockingTestGormDB(t, state)).SyncPayPalSubscriptionWebhook(context.Background(), PayPalWebhookSyncParams{
			ProviderEventID: "WH-OK-1",
			EventType:       "BILLING.SUBSCRIPTION.ACTIVATED",
			OrderID:         "ord-sub",
			SubscriptionID:  "I-PP-1",
			PaymentID:       "I-PP-1",
			Status:          entities.PaymentStatusApproved,
			SubStatus:       "active",
		})
		if err != nil || res.AlreadyProcessed || res.Status != entities.PaymentStatusApproved {
			t.Fatalf("unexpected PayPal webhook approval result: %+v err=%v", res, err)
		}
		if len(state.execs) < 3 || !hasPrefixEvent(state.events, "COMMIT") {
			t.Fatalf("expected order + subscription + entitlement + event writes and COMMIT, execs=%d events=%v", len(state.execs), state.events)
		}
	})

	t.Run("SyncPayPalSubscriptionWebhook revokes subscription entitlement, subscriptions, and access_tier on cancellation", func(t *testing.T) {
		state := &mockDBState{
			onQuery: func(q string, _ []driver.Value) (queryResponse, bool) {
				switch {
				case strings.Contains(q, "`orders`"):
					return queryResponse{
						columns: []string{"id", "user_id", "product_id", "provider", "amount_cents", "currency", "status"},
						rows:    [][]driver.Value{{"ord-sub", "stu-1", "prod-sub", "paypal", int64(797), "USD", "approved"}},
					}, true
				case strings.Contains(q, "`products`"):
					return queryResponse{
						columns: []string{"id", "course_id", "product_type"},
						rows:    [][]driver.Value{{"prod-sub", nil, "monthly_subscription"}},
					}, true
				case strings.Contains(strings.ToLower(q), "count(*)"):
					return queryResponse{columns: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, true
				}
				return queryResponse{}, false
			},
		}
		res, err := NewMySQLBillingRepository(newLockingTestGormDB(t, state)).SyncPayPalSubscriptionWebhook(context.Background(), PayPalWebhookSyncParams{
			ProviderEventID: "WH-CANCEL-1",
			EventType:       "BILLING.SUBSCRIPTION.CANCELLED",
			OrderID:         "ord-sub",
			SubscriptionID:  "I-PP-1",
			Status:          entities.PaymentStatusCancelled,
			SubStatus:       "cancelled",
		})
		if err != nil || res.Status != entities.PaymentStatusCancelled {
			t.Fatalf("unexpected cancellation result: %+v err=%v", res, err)
		}
		revertedUser, cancelledSub := false, false
		for _, ex := range state.execs {
			if strings.Contains(ex.sql, "UPDATE `users`") {
				revertedUser = true
			}
			if strings.Contains(ex.sql, "UPDATE `subscriptions`") {
				cancelledSub = true
			}
		}
		if !revertedUser || !cancelledSub {
			t.Fatalf("expected subscription cancellation to cancel subscriptions (%v) and revert user access_tier (%v)", cancelledSub, revertedUser)
		}
	})

	t.Run("ApprovePayPalCourseOrder approves one-time course without subscription row", func(t *testing.T) {
		state := &mockDBState{
			onQuery: func(q string, _ []driver.Value) (queryResponse, bool) {
				switch {
				case strings.Contains(q, "`orders`"):
					return queryResponse{
						columns: []string{"id", "user_id", "product_id", "provider", "amount_cents", "currency", "status"},
						rows:    [][]driver.Value{{"ord-c1", "stu-1", "prod-c1", "paypal", int64(2990), "PEN", "pending"}},
					}, true
				case strings.Contains(q, "`products`"):
					return queryResponse{
						columns: []string{"id", "course_id", "product_type"},
						rows:    [][]driver.Value{{"prod-c1", "crs-1", "one_time_course"}},
					}, true
				}
				return queryResponse{}, false
			},
		}
		approved, err := NewMySQLBillingRepository(newLockingTestGormDB(t, state)).ApprovePayPalCourseOrder(context.Background(), "stu-1", "PP-ORD-1", "ord-c1", "CAP-1")
		if err != nil || approved.Status != entities.PaymentStatusApproved {
			t.Fatalf("expected approved course order, got %+v err=%v", approved, err)
		}
		for _, ex := range state.execs {
			if strings.Contains(ex.sql, "INSERT INTO `subscriptions`") {
				t.Fatalf("one_time_course approval must not write subscriptions table: %s", ex.sql)
			}
		}
	})
}
