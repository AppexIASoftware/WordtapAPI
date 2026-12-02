package notificationdispatch

import (
	"context"
	"testing"
	"time"
)

type stubScheduledStore struct {
	users         []ScheduledUser
	gotHourStart  time.Time
}

func (s *stubScheduledStore) ListDueCandidateUsers(_ context.Context, hourStartUTC time.Time) ([]ScheduledUser, error) {
	s.gotHourStart = hourStartUTC
	return s.users, nil
}

type stubDispatcher struct {
	dispatched []string
}

func (d *stubDispatcher) Handle(_ context.Context, cmd DispatchDailyWordCommand) (*DispatchDailyWordResult, error) {
	d.dispatched = append(d.dispatched, cmd.UserID)
	return &DispatchDailyWordResult{Dispatched: true}, nil
}

func TestScheduledPushWorker_TimezoneAndDedupe(t *testing.T) {
	// 2026-11-21 is Saturday (Weekday = 6).
	// At 14:15 UTC: America/Lima (UTC-5) is 09:15; UTC is 14:15.
	nowUTC := time.Date(2026, 11, 21, 14, 15, 0, 0, time.UTC)

	store := &stubScheduledStore{
		users: []ScheduledUser{
			{UserID: "u-lima-random", Timezone: "America/Lima", Mode: "random"},
			{UserID: "u-utc-custom-match", Timezone: "UTC", Mode: "custom", Schedules: []ScheduledSlot{{LocalTime: "14:00:00", DaysOfWeek: "6"}}},
			{UserID: "u-utc-wrong-day", Timezone: "UTC", Mode: "custom", Schedules: []ScheduledSlot{{LocalTime: "14:00:00", DaysOfWeek: "1,2"}}},
		},
	}
	disp := &stubDispatcher{}
	worker := NewScheduledPushWorker(store, disp)

	sent, err := worker.RunOnce(context.Background(), nowUTC)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expectedHour := time.Date(2026, 11, 21, 14, 0, 0, 0, time.UTC)
	if !store.gotHourStart.Equal(expectedHour) {
		t.Fatalf("expected truncated hour %v, got %v", expectedHour, store.gotHourStart)
	}
	if sent != 2 || len(disp.dispatched) != 2 {
		t.Fatalf("expected 2 dispatched users, got sent=%d list=%v", sent, disp.dispatched)
	}
	if disp.dispatched[0] != "u-lima-random" || disp.dispatched[1] != "u-utc-custom-match" {
		t.Fatalf("unexpected dispatched order: %v", disp.dispatched)
	}
}

func TestScheduledPushWorker_RFC3339AndSundayISODay(t *testing.T) {
	// 2026-11-22 is Sunday (Go Weekday = 0, ISO/App Weekday = 7).
	nowUTC := time.Date(2026, 11, 22, 14, 15, 0, 0, time.UTC)

	store := &stubScheduledStore{
		users: []ScheduledUser{
			{
				UserID:   "u-lima-sunday-rfc3339",
				Timezone: "America/Lima",
				Mode:     "custom",
				Schedules: []ScheduledSlot{
					{LocalTime: "2008-11-30T09:00:00Z", DaysOfWeek: "1,2,3,4,5,6,7"},
				},
			},
			{
				UserID:   "u-lima-monday-only",
				Timezone: "America/Lima",
				Mode:     "custom",
				Schedules: []ScheduledSlot{
					{LocalTime: "09:00:00", DaysOfWeek: "1"},
				},
			},
		},
	}
	disp := &stubDispatcher{}
	worker := NewScheduledPushWorker(store, disp)

	sent, err := worker.RunOnce(context.Background(), nowUTC)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sent != 1 || len(disp.dispatched) != 1 || disp.dispatched[0] != "u-lima-sunday-rfc3339" {
		t.Fatalf("expected only u-lima-sunday-rfc3339, got sent=%d list=%v", sent, disp.dispatched)
	}
}
