package notificationdispatch

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"
)

// ScheduledUser represents an active user with daily-word push preferences.
type ScheduledUser struct {
	UserID    string
	Timezone  string
	Mode      string
	Schedules []ScheduledSlot
}

// ScheduledSlot represents an enabled custom schedule slot (HH:MM and days 0..6).
type ScheduledSlot struct {
	LocalTime  string // "HH:MM" or "HH:MM:SS"
	DaysOfWeek string // comma-separated 0..6 (Sunday=0)
}

// ScheduledPushStore reads eligible users who have not yet received a daily word in the current hour.
type ScheduledPushStore interface {
	ListDueCandidateUsers(ctx context.Context, hourStartUTC time.Time) ([]ScheduledUser, error)
}

// DailyWordDispatcher abstracts DispatchDailyWordHandler for testing.
type DailyWordDispatcher interface {
	Handle(ctx context.Context, cmd DispatchDailyWordCommand) (*DispatchDailyWordResult, error)
}

// ScheduledPushWorker dispatches daily-word notifications based on each user's local timezone.
type ScheduledPushWorker struct {
	store      ScheduledPushStore
	dispatcher DailyWordDispatcher
}

func NewScheduledPushWorker(store ScheduledPushStore, dispatcher DailyWordDispatcher) *ScheduledPushWorker {
	return &ScheduledPushWorker{store: store, dispatcher: dispatcher}
}

// Start runs RunOnce periodically until ctx is cancelled.
func (w *ScheduledPushWorker) Start(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if _, err := w.RunOnce(ctx, now.UTC()); err != nil {
				log.Printf("scheduled push worker error: %v", err)
			}
		}
	}
}

// RunOnce evaluates all eligible users at nowUTC and dispatches due daily-word pushes.
func (w *ScheduledPushWorker) RunOnce(ctx context.Context, nowUTC time.Time) (int, error) {
	hourStartUTC := nowUTC.UTC().Truncate(time.Hour)
	users, err := w.store.ListDueCandidateUsers(ctx, hourStartUTC)
	if err != nil {
		return 0, err
	}

	sent := 0
	for _, u := range users {
		if !IsUserDueAt(u, nowUTC) {
			continue
		}
		res, err := w.dispatcher.Handle(ctx, DispatchDailyWordCommand{UserID: u.UserID})
		if err == nil && res != nil && res.Dispatched {
			sent++
		}
	}
	return sent, nil
}

// IsUserDueAt returns true when the user's local time matches an active slot (or 09:00 in random mode).
func IsUserDueAt(u ScheduledUser, nowUTC time.Time) bool {
	loc := time.UTC
	if tz := strings.TrimSpace(u.Timezone); tz != "" {
		if loaded, err := time.LoadLocation(tz); err == nil {
			loc = loaded
		}
	}
	localNow := nowUTC.In(loc)

	if u.Mode == "custom" && len(u.Schedules) > 0 {
		for _, slot := range u.Schedules {
			if slotMatchesLocalTime(slot, localNow) {
				return true
			}
		}
		return false
	}

	return localNow.Hour() == 9
}

func parseSlotHour(raw string) (int, bool) {
	t := strings.TrimSpace(raw)
	if parsed, err := time.Parse(time.RFC3339, t); err == nil {
		return parsed.Hour(), true
	}
	parts := strings.Split(t, ":")
	if len(parts) < 2 {
		return 0, false
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, false
	}
	return hour, true
}

func slotMatchesLocalTime(slot ScheduledSlot, localNow time.Time) bool {
	hour, ok := parseSlotHour(slot.LocalTime)
	if !ok || hour != localNow.Hour() {
		return false
	}
	if strings.TrimSpace(slot.DaysOfWeek) == "" {
		return true
	}
	goWeekday := int(localNow.Weekday())
	isoWeekday := goWeekday
	if isoWeekday == 0 {
		isoWeekday = 7
	}
	goStr := strconv.Itoa(goWeekday)
	isoStr := strconv.Itoa(isoWeekday)
	for _, d := range strings.Split(slot.DaysOfWeek, ",") {
		trimmed := strings.TrimSpace(d)
		if trimmed == goStr || trimmed == isoStr {
			return true
		}
	}
	return false
}
