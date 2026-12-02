package notificationdispatch

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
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

	due := make([]SM2ReminderCandidate, 0, len(candidates))
	for _, c := range candidates {
		su := ScheduledUser{
			UserID:    c.UserID,
			Timezone:  c.Timezone,
			Mode:      c.Mode,
			Schedules: c.Schedules,
		}
		if IsUserDueAt(su, nowUTC) {
			due = append(due, c)
		}
	}
	if len(due) == 0 {
		return 0, nil
	}

	actionURL := "/daily-review"
	notifications := make([]entities.Notification, len(due))
	dueUserIDs := make([]string, len(due))
	for i, c := range due {
		title := fmt.Sprintf("Tienes %d palabras para repasar hoy", c.DueCount)
		body := "Mantén tu retención al día completando una sesión breve de repaso."
		notifications[i] = entities.Notification{
			ID:               uuid.NewString(),
			UserID:           c.UserID,
			NotificationType: entities.NotificationTypeReminder,
			Title:            title,
			Body:             body,
			ActionURL:        &actionURL,
			SentAt:           &nowUTC,
			CreatedAt:        nowUTC,
		}
		dueUserIDs[i] = c.UserID
	}

	if w.inboxRepo != nil {
		if err := w.inboxRepo.CreateBatch(ctx, notifications); err != nil {
			return 0, err
		}
	}

	if w.pushSender != nil && w.deviceRepo != nil {
		tokensByUser := fetchTokensMap(ctx, w.deviceRepo, dueUserIDs)
		dispatchPushJobsConcurrently(ctx, w.pushSender, due, notifications, tokensByUser, actionURL)
	}
	return len(due), nil
}

type tokenMapProvider interface {
	GetTokensByUsersMap(ctx context.Context, userIDs []string) (map[string][]string, error)
}

func fetchTokensMap(ctx context.Context, deviceRepo domainRepo.DeviceRepository, userIDs []string) map[string][]string {
	if batchRepo, ok := deviceRepo.(tokenMapProvider); ok {
		if m, err := batchRepo.GetTokensByUsersMap(ctx, userIDs); err == nil {
			return m
		}
	}
	out := make(map[string][]string, len(userIDs))
	for _, uid := range userIDs {
		if tokens, err := deviceRepo.GetTokensByUser(ctx, uid); err == nil && len(tokens) > 0 {
			out[uid] = tokens
		}
	}
	return out
}

type pushDispatchJob struct {
	token string
	title string
	body  string
}

func dispatchPushJobsConcurrently(
	ctx context.Context,
	sender push.PushSender,
	due []SM2ReminderCandidate,
	notifications []entities.Notification,
	tokensByUser map[string][]string,
	actionURL string,
) {
	jobs := make([]pushDispatchJob, 0, len(due))
	for i, c := range due {
		for _, tok := range tokensByUser[c.UserID] {
			jobs = append(jobs, pushDispatchJob{
				token: tok,
				title: notifications[i].Title,
				body:  notifications[i].Body,
			})
		}
	}
	data := map[string]string{
		"type":       string(entities.NotificationTypeReminder),
		"action_url": actionURL,
	}
	runPushJobPool(ctx, sender, jobs, data)
}

func runPushJobPool(
	ctx context.Context,
	sender push.PushSender,
	jobs []pushDispatchJob,
	data map[string]string,
) int {
	if len(jobs) == 0 {
		return 0
	}
	ch := make(chan pushDispatchJob, len(jobs))
	for _, j := range jobs {
		ch <- j
	}
	close(ch)

	workerCount := 8
	if len(jobs) < workerCount {
		workerCount = len(jobs)
	}
	var sent atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				if err := sender.Send(ctx, j.token, j.title, j.body, data); err == nil {
					sent.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	return int(sent.Load())
}
