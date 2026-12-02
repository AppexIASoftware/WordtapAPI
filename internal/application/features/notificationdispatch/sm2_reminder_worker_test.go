package notificationdispatch

import (
	"context"
	"testing"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/inbox"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

type stubSM2ReminderStore struct {
	candidates []SM2ReminderCandidate
}

func (s *stubSM2ReminderStore) ListSM2ReminderCandidates(_ context.Context, _ time.Time, _ int, _ int) ([]SM2ReminderCandidate, error) {
	return s.candidates, nil
}

type stubSettingRepoForWorker struct {
	raw string
}

func (s *stubSettingRepoForWorker) Get(_ context.Context, _ string) (*entities.PlatformSetting, error) {
	if s.raw == "" {
		return nil, nil
	}
	return &entities.PlatformSetting{Key: entities.SettingKeySM2Policy, Value: s.raw}, nil
}
func (s *stubSettingRepoForWorker) Set(_ context.Context, _ string, _ string) error { return nil }
func (s *stubSettingRepoForWorker) GetAll(_ context.Context) ([]entities.PlatformSetting, error) {
	return nil, nil
}

type stubInboxForWorker struct {
	items []*entities.Notification
}

func (s *stubInboxForWorker) Create(_ context.Context, n *entities.Notification) error {
	s.items = append(s.items, n)
	return nil
}
func (s *stubInboxForWorker) CreateBatch(_ context.Context, batch []entities.Notification) error {
	for i := range batch {
		item := batch[i]
		s.items = append(s.items, &item)
	}
	return nil
}
func (s *stubInboxForWorker) List(_ context.Context, _ string, _ int, _ *inbox.Cursor) (inbox.Page, error) {
	return inbox.Page{}, nil
}
func (s *stubInboxForWorker) UnreadCount(_ context.Context, _ string) (int64, error) {
	return 0, nil
}
func (s *stubInboxForWorker) MarkRead(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

type stubDeviceForWorker struct{ tokens []string }

func (s *stubDeviceForWorker) RegisterDevice(_ context.Context, _ *entities.UserDevice) error {
	return nil
}
func (s *stubDeviceForWorker) RevokeToken(_ context.Context, _, _ string) error { return nil }
func (s *stubDeviceForWorker) GetTokensByUser(_ context.Context, _ string) ([]string, error) {
	return s.tokens, nil
}
func (s *stubDeviceForWorker) GetTokensByUsers(_ context.Context, _ []string) ([]string, error) {
	return s.tokens, nil
}
func (s *stubDeviceForWorker) GetAllTokens(_ context.Context) ([]string, error) {
	return s.tokens, nil
}
func (s *stubDeviceForWorker) CountActiveTokens(_ context.Context) (int64, error) {
	return int64(len(s.tokens)), nil
}

type stubPushForWorker struct{ count int }

func (s *stubPushForWorker) Send(_ context.Context, _, _, _ string, _ map[string]string) error {
	s.count++
	return nil
}

func TestSM2ReminderWorkerRunOnce(t *testing.T) {
	nowUTC := time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)
	store := &stubSM2ReminderStore{
		candidates: []SM2ReminderCandidate{
			{UserID: "u-due", Timezone: "UTC", Mode: "random", DueCount: 5},
			{UserID: "u-off-hour", Timezone: "America/Lima", Mode: "random", DueCount: 4},
		},
	}
	inboxRepo := &stubInboxForWorker{}
	pushSender := &stubPushForWorker{}

	worker := NewSM2ReminderWorker(
		store,
		&stubSettingRepoForWorker{},
		inboxRepo,
		&stubDeviceForWorker{tokens: []string{"tok-1"}},
		pushSender,
	)

	sent, err := worker.RunOnce(context.Background(), nowUTC)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sent != 1 || len(inboxRepo.items) != 1 || pushSender.count != 1 {
		t.Fatalf("expected 1 reminder sent, got sent=%d inbox=%d push=%d", sent, len(inboxRepo.items), pushSender.count)
	}

	workerDisabled := NewSM2ReminderWorker(
		store,
		&stubSettingRepoForWorker{raw: `{"auto_reminder_enabled":false}`},
		inboxRepo,
		&stubDeviceForWorker{tokens: []string{"tok-1"}},
		pushSender,
	)
	sentDisabled, err := workerDisabled.RunOnce(context.Background(), nowUTC)
	if err != nil || sentDisabled != 0 {
		t.Fatalf("expected 0 when auto_reminder_enabled=false, got sent=%d err=%v", sentDisabled, err)
	}
}
