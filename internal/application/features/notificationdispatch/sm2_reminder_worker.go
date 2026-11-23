package notificationdispatch

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/inbox"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/push"
)

// SM2ReminderCandidate represents a student with pending due reviews and reminder schedule prefs.
type SM2ReminderCandidate struct {
	UserID    string
	Timezone  string
	Mode      string
	Schedules []ScheduledSlot
	DueCount  int
}

// SM2ReminderStore queries students eligible for automated spaced-repetition reminders.
type SM2ReminderStore interface {
	ListSM2ReminderCandidates(ctx context.Context, nowUTC time.Time, minDue int, cooldownHours int) ([]SM2ReminderCandidate, error)
}

// SM2ReminderWorker dispatches automated spaced-repetition review reminders honoring user schedules and policy.
type SM2ReminderWorker struct {
	store       SM2ReminderStore
	settingRepo domainRepo.PlatformSettingRepository
	inboxRepo   inbox.Repository
	deviceRepo  domainRepo.DeviceRepository
	pushSender  push.PushSender
}

// NewSM2ReminderWorker builds an SM2ReminderWorker.
func NewSM2ReminderWorker(
	store SM2ReminderStore,
	settingRepo domainRepo.PlatformSettingRepository,
	inboxRepo inbox.Repository,
	deviceRepo domainRepo.DeviceRepository,
	pushSender push.PushSender,
) *SM2ReminderWorker {
	return &SM2ReminderWorker{
		store:       store,
		settingRepo: settingRepo,
		inboxRepo:   inboxRepo,
		deviceRepo:  deviceRepo,
		pushSender:  pushSender,
	}
}

// Start runs RunOnce periodically until ctx is cancelled.
func (w *SM2ReminderWorker) Start(ctx context.Context, interval time.Duration) {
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
				log.Printf("sm2 reminder worker error: %v", err)
			}
		}
	}
}

// RunOnce checks configured SM-2 policy and sends due-review notifications to eligible students.
func (w *SM2ReminderWorker) RunOnce(ctx context.Context, nowUTC time.Time) (int, error) {
	policy := entities.DefaultSM2Policy()
	if w.settingRepo != nil {
		if setting, err := w.settingRepo.Get(ctx, entities.SettingKeySM2Policy); err == nil && setting != nil {
			policy = entities.ParseSM2PolicyJSON(setting.Value)
		}
	}
	if !policy.AutoReminderEnabled {
		return 0, nil
	}

	candidates, err := w.store.ListSM2ReminderCandidates(ctx, nowUTC, policy.AutoReminderMinDue, policy.AutoReminderCooldownH)
	if err != nil {
		return 0, err
	}

	sent := 0
	actionURL := "/daily-review"
	for _, c := range candidates {
		su := ScheduledUser{
			UserID:    c.UserID,
			Timezone:  c.Timezone,
			Mode:      c.Mode,
			Schedules: c.Schedules,
		}
		if !IsUserDueAt(su, nowUTC) {
			continue
		}

		title := fmt.Sprintf("Tienes %d palabras para repasar hoy", c.DueCount)
		body := "Mantén tu retención al día completando una sesión breve de repaso."
		if w.inboxRepo != nil {
			if err := w.inboxRepo.Create(ctx, &entities.Notification{
				ID:               uuid.NewString(),
				UserID:           c.UserID,
				NotificationType: entities.NotificationTypeReminder,
				Title:            title,
				Body:             body,
				ActionURL:        &actionURL,
				SentAt:           &nowUTC,
				CreatedAt:        nowUTC,
			}); err != nil {
				continue
			}
		}

		if w.pushSender != nil && w.deviceRepo != nil {
			if tokens, err := w.deviceRepo.GetTokensByUser(ctx, c.UserID); err == nil {
				data := map[string]string{
					"type":       string(entities.NotificationTypeReminder),
					"action_url": actionURL,
				}
				for _, token := range tokens {
					_ = w.pushSender.Send(ctx, token, title, body, data)
				}
			}
		}
		sent++
	}
	return sent, nil
}
