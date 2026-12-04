package billing_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	infraRepo "github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/repositories"
	restMiddleware "github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/middleware"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/billing"
)

type stubBillingStore struct {
	lastPayPalWh      infraRepo.PayPalWebhookSyncParams
	lastActivate      infraRepo.PayPalActivateParams
	lastCourseApprove struct {
		userID, ppOrderID, customOrderID, captureID string
	}
	lastSettle struct {
		adminID, teacherID, orderID, ref string
	}
	courses       []infraRepo.AdminMonetizationCourseRow
	payments      *infraRepo.AdminBillingPaymentsSummary
	lastTeacher   string
	order         *entities.Order
	orderErr      error
	usedTrial     bool
	attachedOrder string
	attachedSub   string
}

func (s *stubBillingStore) CreateCourseOrder(_ context.Context, userID, courseID, provider, _ string) (*entities.Order, error) {
	if s.orderErr != nil {
		return nil, s.orderErr
	}
	if s.order != nil {
		return s.order, nil
	}
	return &entities.Order{
		ID:                  "ord-1",
		UserID:              userID,
		ProductID:           "prod-" + courseID,
		Provider:            provider,
		AmountCents:         2990,
		TeacherSplitPct:     70,
		TeacherAmountCents:  2093,
		PlatformAmountCents: 897,
		Currency:            entities.CurrencyPEN,
		Status:              entities.PaymentStatusPending,
		Product:             &entities.Product{ID: "prod-" + courseID, Name: "Curso Test"},
	}, nil
}

func (s *stubBillingStore) CreateSubscriptionOrder(_ context.Context, userID, provider string, priceCents int, _ string) (*entities.Order, error) {
	return &entities.Order{ID: "ord-sub", UserID: userID, ProductID: "prod-sub", Provider: provider, AmountCents: priceCents, Currency: entities.CurrencyUSD, Status: entities.PaymentStatusPending}, nil
}

func (s *stubBillingStore) ListStudentEntitlements(_ context.Context, _ string) (*infraRepo.StudentEntitlementSummary, error) {
	return &infraRepo.StudentEntitlementSummary{HasActiveSubscription: true, Currency: entities.CurrencyPEN, CourseIDs: []string{"c-real"}}, nil
}

func (s *stubBillingStore) ListMonetizationOverviewCourses(_ context.Context, instructorID string) ([]infraRepo.AdminMonetizationCourseRow, error) {
	s.lastTeacher = instructorID
	return s.courses, nil
}

func (s *stubBillingStore) ApprovePayPalCourseOrder(_ context.Context, userID, paypalOrderID, customOrderID, captureID string) (*entities.Order, error) {
	s.lastCourseApprove.userID = userID
	s.lastCourseApprove.ppOrderID = paypalOrderID
	s.lastCourseApprove.customOrderID = customOrderID
	s.lastCourseApprove.captureID = captureID
	return &entities.Order{
		ID:        "ord-1",
		UserID:    userID,
		Status:    entities.PaymentStatusApproved,
		Currency:  entities.CurrencyPEN,
		Provider:  "paypal",
	}, nil
}

func (s *stubBillingStore) SettleCourseOrders(_ context.Context, adminUserID, teacherID, orderID, reference string) (int64, error) {
	s.lastSettle.adminID = adminUserID
	s.lastSettle.teacherID = teacherID
	s.lastSettle.orderID = orderID
	s.lastSettle.ref = reference
	return 1, nil
}

func (s *stubBillingStore) HasUsedTrial(_ context.Context, _ string) (bool, error) {
	return s.usedTrial, nil
}

func (s *stubBillingStore) AttachOrderCheckoutID(_ context.Context, orderID, checkoutID string) error {
	s.attachedOrder = orderID
	s.attachedSub = checkoutID
	return nil
}

func (s *stubBillingStore) ActivatePayPalSubscription(_ context.Context, params infraRepo.PayPalActivateParams) error {
	s.lastActivate = params
	return nil
}

func (s *stubBillingStore) SyncPayPalSubscriptionWebhook(_ context.Context, params infraRepo.PayPalWebhookSyncParams) (*infraRepo.WebhookProcessResult, error) {
	s.lastPayPalWh = params
	return &infraRepo.WebhookProcessResult{OrderID: params.OrderID, Status: params.Status}, nil
}

func (s *stubBillingStore) ListAdminBillingPayments(_ context.Context, instructorID string, _ int) (*infraRepo.AdminBillingPaymentsSummary, error) {
	s.lastTeacher = instructorID
	if s.payments != nil {
		return s.payments, nil
	}
	return &infraRepo.AdminBillingPaymentsSummary{Payments: []infraRepo.AdminBillingPaymentRow{}}, nil
}

type stubSettings struct{ items []entities.PlatformSetting }

func (s *stubSettings) Get(_ context.Context, key string) (*entities.PlatformSetting, error) {
	for i := range s.items {
		if s.items[i].Key == key {
			return &s.items[i], nil
		}
	}
	return nil, nil
}
func (s *stubSettings) Set(context.Context, string, string) error              { return nil }
func (s *stubSettings) GetAll(context.Context) ([]entities.PlatformSetting, error) { return s.items, nil }

type stubPayPalClient struct {
	configured     bool
	lastInput      billing.PayPalCreateSubscriptionInput
	lastOrderInput billing.PayPalCreateOrderInput
	created        *billing.PayPalCreatedSubscription
	details        *billing.PayPalSubscriptionDetails
	orderCreated   *billing.PayPalCreatedOrder
	orderDetails   *billing.PayPalOrderDetails
	sigOK          bool
	sigErr         error
}

func (p *stubPayPalClient) IsConfigured() bool { return p.configured }

func (p *stubPayPalClient) CreateSubscription(_ context.Context, input billing.PayPalCreateSubscriptionInput) (*billing.PayPalCreatedSubscription, error) {
	p.lastInput = input
	if p.created != nil {
		return p.created, nil
	}
	return &billing.PayPalCreatedSubscription{
		SubscriptionID: "I-PP-123",
		ApprovalURL:    "https://www.sandbox.paypal.com/webapps/billing/subscriptions?ba_token=BA-123",
		PlanID:         "P-PLAN-1",
	}, nil
}

func (p *stubPayPalClient) GetSubscription(_ context.Context, _ string) (*billing.PayPalSubscriptionDetails, error) {
	if p.details != nil {
		return p.details, nil
	}
	return &billing.PayPalSubscriptionDetails{ID: "I-PP-123", Status: "ACTIVE", CustomID: "ord-sub"}, nil
}

func (p *stubPayPalClient) CreateOrder(_ context.Context, input billing.PayPalCreateOrderInput) (*billing.PayPalCreatedOrder, error) {
	p.lastOrderInput = input
	if p.orderCreated != nil {
		return p.orderCreated, nil
	}
	return &billing.PayPalCreatedOrder{
		PayPalOrderID: "PP-ORD-99",
		ApprovalURL:   "https://www.sandbox.paypal.com/checkoutnow?token=PP-ORD-99",
	}, nil
}

func (p *stubPayPalClient) CaptureOrder(_ context.Context, _ string) (*billing.PayPalOrderDetails, error) {
	if p.orderDetails != nil {
		return p.orderDetails, nil
	}
	return &billing.PayPalOrderDetails{
		ID:        "PP-ORD-99",
		Status:    "COMPLETED",
		CustomID:  "ord-1",
		CaptureID: "CAP-99",
	}, nil
}

func (p *stubPayPalClient) GetOrder(ctx context.Context, id string) (*billing.PayPalOrderDetails, error) {
	return p.CaptureOrder(ctx, id)
}

func (p *stubPayPalClient) VerifyWebhookSignature(_ context.Context, _ billing.PayPalWebhookHeaders, _ []byte) (bool, error) {
	return p.sigOK, p.sigErr
}

func setupBillingTestEcho(store *stubBillingStore, settings *stubSettings, pp billing.PayPalClient) *echo.Echo {
	e := echo.New()
	v1 := e.Group("/api/v1")
	auth := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			role := c.Request().Header.Get("X-Test-Role")
			if role == "" {
				role = string(entities.RoleStudent)
			}
			userID := c.Request().Header.Get("X-Test-User")
			if userID == "" && c.Request().Header.Get("X-Test-Empty-User") == "" {
				userID = "usr-1"
			}
			c.Set("user_id", userID)
			c.Set("user_role", role)
			return next(c)
		}
	}
	br := billing.NewBillingRouter(store, settings).
		WithPayPalClient(pp)
	br.RegisterRoutes(v1, auth, restMiddleware.RequireRole(entities.RoleStudent), nil)
	mr := billing.NewMonetizationAdminRouter(store, settings)
	mr.RegisterRoutes(v1, auth, restMiddleware.RequireRole(entities.RoleInstructor, entities.RoleAdmin), restMiddleware.RequireRole(entities.RoleAdmin))
	return e
}

func TestBillingRouter_CheckoutAndEntitlementsInPEN(t *testing.T) {
	store := &stubBillingStore{}
	settings := &stubSettings{items: []entities.PlatformSetting{
		{Key: "monetization_plans_config", Value: `{"subPrice":34.9,"exchangeRatePen":3.75,"currency":"PEN"}`},
	}}
	pp := &stubPayPalClient{configured: true}
	e := setupBillingTestEcho(store, settings, pp)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/billing/checkout/course/c-1", bytes.NewBufferString(`{"provider":"paypal"}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var res map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	if res["currency"] != "PEN" || res["amount_cents"] != float64(2990) || res["provider"] != "paypal" ||
		res["paypal_order_id"] != "PP-ORD-99" || res["approval_url"] == "" {
		t.Fatalf("unexpected course checkout payload: %+v", res)
	}
	if store.attachedOrder != "ord-1" || store.attachedSub != "PP-ORD-99" || pp.lastOrderInput.AmountUSDCents != 797 {
		t.Fatalf("expected attached PP-ORD-99 with 797 USD cents, got order=%q sub=%q usd=%d", store.attachedOrder, store.attachedSub, pp.lastOrderInput.AmountUSDCents)
	}

	// Confirm PayPal one-time course capture
	reqConfirmCourse := httptest.NewRequest(http.MethodPost, "/api/v1/billing/paypal/course/confirm", bytes.NewBufferString(`{"paypal_order_id":"PP-ORD-99"}`))
	reqConfirmCourse.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	recConfirmCourse := httptest.NewRecorder()
	e.ServeHTTP(recConfirmCourse, reqConfirmCourse)
	if recConfirmCourse.Code != http.StatusOK || store.lastCourseApprove.ppOrderID != "PP-ORD-99" || store.lastCourseApprove.captureID != "CAP-99" {
		t.Fatalf("expected confirmed PayPal course order, code=%d body=%s approve=%+v", recConfirmCourse.Code, recConfirmCourse.Body.String(), store.lastCourseApprove)
	}

	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/billing/checkout/course/c-1", bytes.NewBufferString(`{"provider":"stripe"}`))
	reqBad.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	recBad := httptest.NewRecorder()
	e.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting stripe provider, got %d", recBad.Code)
	}

	reqSubBad := httptest.NewRequest(http.MethodPost, "/api/v1/billing/checkout/subscription", bytes.NewBufferString(`{"provider":"mercadopago"}`))
	reqSubBad.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	recSubBad := httptest.NewRecorder()
	e.ServeHTTP(recSubBad, reqSubBad)
	if recSubBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting mercadopago provider, got %d", recSubBad.Code)
	}

	recEnt := httptest.NewRecorder()
	e.ServeHTTP(recEnt, httptest.NewRequest(http.MethodGet, "/api/v1/billing/entitlements/me", nil))
	if recEnt.Code != http.StatusOK {
		t.Fatalf("expected 200 entitlements, got %d", recEnt.Code)
	}
	var ent infraRepo.StudentEntitlementSummary
	_ = json.Unmarshal(recEnt.Body.Bytes(), &ent)
	if !ent.HasActiveSubscription || ent.Currency != "PEN" || len(ent.CourseIDs) != 1 || ent.CourseIDs[0] != "c-real" {
		t.Fatalf("expected real PEN entitlements only, got %+v", ent)
	}
}

func TestBillingRouter_PayPalOnlyWebhooks(t *testing.T) {
	store := &stubBillingStore{}
	eNoPP := setupBillingTestEcho(store, &stubSettings{}, nil)

	for _, provider := range []string{"stripe", "mercadopago", "apple", "google"} {
		rec := httptest.NewRecorder()
		eNoPP.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payments/"+provider, bytes.NewBufferString(`{}`)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for discarded webhook provider %s, got %d", provider, rec.Code)
		}
	}

	recNoCfg := httptest.NewRecorder()
	eNoPP.ServeHTTP(recNoCfg, httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payments/paypal", bytes.NewBufferString(`{"id":"WH-1"}`)))
	if recNoCfg.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 fail-closed when PayPal client is unconfigured, got %d", recNoCfg.Code)
	}

	ppBadSig := &stubPayPalClient{configured: true, sigOK: false}
	eBadSig := setupBillingTestEcho(store, &stubSettings{}, ppBadSig)
	recBadSig := httptest.NewRecorder()
	eBadSig.ServeHTTP(recBadSig, httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payments/paypal", bytes.NewBufferString(`{"id":"WH-1"}`)))
	if recBadSig.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when PayPal signature is invalid, got %d", recBadSig.Code)
	}
}

func TestMonetizationAdminRouter_OverviewAndRBAC(t *testing.T) {
	store := &stubBillingStore{
		courses: []infraRepo.AdminMonetizationCourseRow{{ID: "c-1", Title: "Inglés IT", Level: "B1", AccessTier: entities.AccessTierCourse, PriceCents: 2990, Currency: entities.CurrencyPEN, Sales: 4, RevenueCents: 11960}},
	}
	settings := &stubSettings{items: []entities.PlatformSetting{
		{Key: "course_min_price_pen", Value: "2500"},
		{Key: "monetization_plans_config", Value: `{"subPrice":29.9,"courseMin":25,"courseMax":100,"teacherSplit":70,"platformSplit":30,"gateways":{"paypal":{"mode":"subscriptions","currency":"USD"},"stripe":{"subPriceId":"legacy"},"apple":{"productId":"legacy"}}}`},
	}}
	e := setupBillingTestEcho(store, settings, nil)

	reqEmpty := httptest.NewRequest(http.MethodGet, "/api/v1/admin/monetization/overview", nil)
	reqEmpty.Header.Set("X-Test-Role", string(entities.RoleInstructor))
	reqEmpty.Header.Set("X-Test-Empty-User", "1")
	recEmpty := httptest.NewRecorder()
	e.ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when user_id is empty, got %d", recEmpty.Code)
	}

	reqStu := httptest.NewRequest(http.MethodGet, "/api/v1/admin/monetization/overview", nil)
	reqStu.Header.Set("X-Test-Role", string(entities.RoleStudent))
	recStu := httptest.NewRecorder()
	e.ServeHTTP(recStu, reqStu)
	if recStu.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for student on overview, got %d", recStu.Code)
	}

	reqTch := httptest.NewRequest(http.MethodGet, "/api/v1/admin/monetization/overview", nil)
	reqTch.Header.Set("X-Test-Role", string(entities.RoleInstructor))
	recTch := httptest.NewRecorder()
	e.ServeHTTP(recTch, reqTch)
	if recTch.Code != http.StatusOK || store.lastTeacher != "usr-1" {
		t.Fatalf("expected instructor-scoped overview, code=%d teacher=%q", recTch.Code, store.lastTeacher)
	}
	var tchResp map[string]any
	_ = json.Unmarshal(recTch.Body.Bytes(), &tchResp)
	plans := tchResp["plans_config"].(map[string]any)
	if plans["gateways"] != nil || plans["courseMin"] != float64(25) || tchResp["currency"] != "PEN" {
		t.Fatalf("expected no gateways and courseMin=25 PEN for instructor, got %+v", tchResp)
	}

	reqAdm := httptest.NewRequest(http.MethodGet, "/api/v1/admin/monetization/overview", nil)
	reqAdm.Header.Set("X-Test-Role", string(entities.RoleAdmin))
	recAdm := httptest.NewRecorder()
	e.ServeHTTP(recAdm, reqAdm)
	if recAdm.Code != http.StatusOK || store.lastTeacher != "" {
		t.Fatalf("expected unscoped admin overview, code=%d teacher=%q", recAdm.Code, store.lastTeacher)
	}
	var admResp map[string]any
	_ = json.Unmarshal(recAdm.Body.Bytes(), &admResp)
	admPlans := admResp["plans_config"].(map[string]any)
	gw := admPlans["gateways"].(map[string]any)
	if len(gw) != 1 || gw["paypal"] == nil {
		t.Fatalf("expected paypal-only gateways in admin overview, got %+v", gw)
	}
}

func TestPayPalSubscriptionFlowAndAdminPayments(t *testing.T) {
	store := &stubBillingStore{
		payments: &infraRepo.AdminBillingPaymentsSummary{
			ActiveSubscriptions:   2,
			TrialingSubscriptions: 1,
			TotalApprovedUsdCents: 1598,
			Payments: []infraRepo.AdminBillingPaymentRow{
				{ID: "ord-1", UserID: "usr-1", UserName: "Ana", Provider: "paypal", AmountCents: 799, Currency: "USD", Status: "approved"},
			},
		},
	}
	settings := &stubSettings{items: []entities.PlatformSetting{
		{Key: "monetization_plans_config", Value: `{"subPrice":29.9,"subPriceUsd":7.99,"exchangeRatePen":3.74,"trialDays":10,"currency":"PEN"}`},
	}}
	pp := &stubPayPalClient{configured: true, sigOK: true}
	e := setupBillingTestEcho(store, settings, pp)

	// 1. Dynamic offer returns PEN + USD + Trial eligibility
	recOffer := httptest.NewRecorder()
	e.ServeHTTP(recOffer, httptest.NewRequest(http.MethodGet, "/api/v1/billing/subscription/offer", nil))
	if recOffer.Code != http.StatusOK {
		t.Fatalf("expected 200 offer, got %d: %s", recOffer.Code, recOffer.Body.String())
	}
	var offer map[string]any
	_ = json.Unmarshal(recOffer.Body.Bytes(), &offer)
	if offer["sub_price_pen"] != float64(29.9) || offer["sub_price_usd"] != float64(7.99) || offer["trial_days"] != float64(10) || offer["trial_eligible"] != true || offer["paypal_enabled"] != true {
		t.Fatalf("unexpected offer payload: %+v", offer)
	}

	// 2. PayPal subscription checkout creates USD order + applies 10-day trial
	reqChk := httptest.NewRequest(http.MethodPost, "/api/v1/billing/checkout/subscription", bytes.NewBufferString(`{"provider":"paypal"}`))
	reqChk.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	recChk := httptest.NewRecorder()
	e.ServeHTTP(recChk, reqChk)
	if recChk.Code != http.StatusCreated {
		t.Fatalf("expected 201 paypal checkout, got %d: %s", recChk.Code, recChk.Body.String())
	}
	var chk map[string]any
	_ = json.Unmarshal(recChk.Body.Bytes(), &chk)
	if chk["currency"] != "USD" || chk["amount_cents"] != float64(799) || chk["trial_applied"] != true || chk["approval_url"] == "" {
		t.Fatalf("unexpected paypal checkout response: %+v", chk)
	}
	if store.attachedSub != "I-PP-123" || pp.lastInput.RegularUSDCents != 799 || pp.lastInput.TrialDays != 10 {
		t.Fatalf("expected attached subscription I-PP-123 with 799 USD cents and 10 trial days, got sub=%q input=%+v", store.attachedSub, pp.lastInput)
	}

	// 3. Returning user who already used trial does not get trial again
	store.usedTrial = true
	reqChkNoTrial := httptest.NewRequest(http.MethodPost, "/api/v1/billing/checkout/subscription", bytes.NewBufferString(`{"provider":"paypal"}`))
	reqChkNoTrial.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	recNoTrial := httptest.NewRecorder()
	e.ServeHTTP(recNoTrial, reqChkNoTrial)
	if recNoTrial.Code != http.StatusCreated || pp.lastInput.TrialDays != 0 {
		t.Fatalf("expected 0 trial days for repeat user, code=%d input=%+v", recNoTrial.Code, pp.lastInput)
	}

	// 4. Confirm subscription endpoint checks PayPal and activates trialing/active
	store.usedTrial = false
	reqConfirm := httptest.NewRequest(http.MethodPost, "/api/v1/billing/paypal/confirm", bytes.NewBufferString(`{"subscription_id":"I-PP-123"}`))
	reqConfirm.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	recConfirm := httptest.NewRecorder()
	e.ServeHTTP(recConfirm, reqConfirm)
	if recConfirm.Code != http.StatusOK || store.lastActivate.SubscriptionID != "I-PP-123" || store.lastActivate.Status != "trialing" {
		t.Fatalf("expected confirmed trialing subscription, code=%d body=%s activate=%+v", recConfirm.Code, recConfirm.Body.String(), store.lastActivate)
	}

	// 4b. Confirm subscription still respects PayPal InTrial=true even if webhook arrived first (usedTrial=true)
	store.usedTrial = true
	pp.details = &billing.PayPalSubscriptionDetails{ID: "I-PP-123", Status: "ACTIVE", CustomID: "ord-sub", InTrial: true}
	reqConfirmTrial := httptest.NewRequest(http.MethodPost, "/api/v1/billing/paypal/confirm", bytes.NewBufferString(`{"subscription_id":"I-PP-123"}`))
	reqConfirmTrial.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	recConfirmTrial := httptest.NewRecorder()
	e.ServeHTTP(recConfirmTrial, reqConfirmTrial)
	if recConfirmTrial.Code != http.StatusOK || store.lastActivate.Status != "trialing" {
		t.Fatalf("expected trialing when PayPal InTrial=true even with usedTrial=true, code=%d activate=%+v", recConfirmTrial.Code, store.lastActivate)
	}

	// 5. Pending PayPal approval returns 409
	pp.details = &billing.PayPalSubscriptionDetails{ID: "I-PP-123", Status: "APPROVAL_PENDING"}
	reqPending := httptest.NewRequest(http.MethodPost, "/api/v1/billing/paypal/confirm", bytes.NewBufferString(`{"subscription_id":"I-PP-123"}`))
	reqPending.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	recPending := httptest.NewRecorder()
	e.ServeHTTP(recPending, reqPending)
	if recPending.Code != http.StatusConflict {
		t.Fatalf("expected 409 for APPROVAL_PENDING, got %d", recPending.Code)
	}

	// 6. PayPal signed webhook updates subscription
	ppBody := []byte(`{"id":"WH-PP-1","event_type":"BILLING.SUBSCRIPTION.ACTIVATED","resource":{"id":"I-PP-123","custom_id":"ord-sub"}}`)
	whReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payments/paypal", bytes.NewReader(ppBody))
	whReq.Header.Set("PAYPAL-TRANSMISSION-ID", "tx-1")
	whReq.Header.Set("PAYPAL-TRANSMISSION-SIG", "sig-1")
	recWh := httptest.NewRecorder()
	e.ServeHTTP(recWh, whReq)
	if recWh.Code != http.StatusOK || store.lastPayPalWh.SubscriptionID != "I-PP-123" || store.lastPayPalWh.Status != entities.PaymentStatusApproved {
		t.Fatalf("expected verified PayPal webhook approval, code=%d body=%s wh=%+v", recWh.Code, recWh.Body.String(), store.lastPayPalWh)
	}

	// 7. Admin payments summary returns real records
	reqPay := httptest.NewRequest(http.MethodGet, "/api/v1/admin/monetization/payments", nil)
	reqPay.Header.Set("X-Test-Role", string(entities.RoleAdmin))
	recPay := httptest.NewRecorder()
	e.ServeHTTP(recPay, reqPay)
	if recPay.Code != http.StatusOK {
		t.Fatalf("expected 200 admin payments, got %d", recPay.Code)
	}

	// 8. Teacher financial detail endpoint enforces RBAC and returns teacher-scoped courses + payments
	store.courses = []infraRepo.AdminMonetizationCourseRow{
		{ID: "c-1", Title: "Curso A", AuthorID: "tch-1", AuthorName: "Profe Ana", Level: "A1", AccessTier: entities.AccessTierCourse, PriceCents: 3000, Currency: entities.CurrencyPEN},
	}
	reqTchDetail := httptest.NewRequest(http.MethodGet, "/api/v1/admin/monetization/teachers/tch-1", nil)
	reqTchDetail.Header.Set("X-Test-Role", string(entities.RoleAdmin))
	recTchDetail := httptest.NewRecorder()
	e.ServeHTTP(recTchDetail, reqTchDetail)
	if recTchDetail.Code != http.StatusOK || store.lastTeacher != "tch-1" {
		t.Fatalf("expected 200 teacher detail scoped to tch-1, code=%d teacher=%q", recTchDetail.Code, store.lastTeacher)
	}
	var tchDetail map[string]any
	_ = json.Unmarshal(recTchDetail.Body.Bytes(), &tchDetail)
	if tchDetail["teacher_name"] != "Profe Ana" {
		t.Fatalf("expected teacher_name=Profe Ana, got %+v", tchDetail)
	}

	reqTchForbidden := httptest.NewRequest(http.MethodGet, "/api/v1/admin/monetization/teachers/other-tch", nil)
	reqTchForbidden.Header.Set("X-Test-Role", string(entities.RoleInstructor))
	recTchForbidden := httptest.NewRecorder()
	e.ServeHTTP(recTchForbidden, reqTchForbidden)
	if recTchForbidden.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when instructor queries another teacher's finance detail, got %d", recTchForbidden.Code)
	}

	// 9. Admin-only manual settlement endpoints reject Moderator/Instructor and succeed for Admin
	for _, role := range []entities.UserRole{entities.RoleModerator, entities.RoleInstructor, entities.RoleStudent} {
		reqSettleDenied := httptest.NewRequest(http.MethodPost, "/api/v1/admin/monetization/orders/ord-1/settle", bytes.NewBufferString(`{"reference":"BCP-123"}`))
		reqSettleDenied.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqSettleDenied.Header.Set("X-Test-Role", string(role))
		recDenied := httptest.NewRecorder()
		e.ServeHTTP(recDenied, reqSettleDenied)
		if recDenied.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for role %s on settle order, got %d", role, recDenied.Code)
		}
	}

	reqSettleAdmin := httptest.NewRequest(http.MethodPost, "/api/v1/admin/monetization/teachers/tch-1/settle", bytes.NewBufferString(`{"reference":"YAPE-998"}`))
	reqSettleAdmin.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	reqSettleAdmin.Header.Set("X-Test-Role", string(entities.RoleAdmin))
	recSettleAdmin := httptest.NewRecorder()
	e.ServeHTTP(recSettleAdmin, reqSettleAdmin)
	if recSettleAdmin.Code != http.StatusOK || store.lastSettle.teacherID != "tch-1" || store.lastSettle.ref != "YAPE-998" {
		t.Fatalf("expected 200 admin settle teacher orders, code=%d body=%s settle=%+v", recSettleAdmin.Code, recSettleAdmin.Body.String(), store.lastSettle)
	}

	// 10. PayPal Orders v2 capture webhook forwards order + capture identifiers
	capBody := []byte(`{"id":"WH-CAP-1","event_type":"PAYMENT.CAPTURE.COMPLETED","resource":{"id":"CAP-99","custom_id":"ord-1","supplementary_data":{"related_ids":{"order_id":"PP-ORD-99"}}}}`)
	capReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payments/paypal", bytes.NewReader(capBody))
	capReq.Header.Set("PAYPAL-TRANSMISSION-ID", "tx-2")
	capReq.Header.Set("PAYPAL-TRANSMISSION-SIG", "sig-2")
	recCap := httptest.NewRecorder()
	e.ServeHTTP(recCap, capReq)
	if recCap.Code != http.StatusOK || store.lastPayPalWh.OrderID != "ord-1" || store.lastPayPalWh.SubscriptionID != "PP-ORD-99" || store.lastPayPalWh.PaymentID != "CAP-99" {
		t.Fatalf("expected capture webhook approval, code=%d body=%s wh=%+v", recCap.Code, recCap.Body.String(), store.lastPayPalWh)
	}
}
