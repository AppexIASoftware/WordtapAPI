package commands

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

type stubQuotaSettingReader struct {
	raw string
}

func (s stubQuotaSettingReader) Get(_ context.Context, key string) (*entities.PlatformSetting, error) {
	if key != entities.SettingKeyTutorPolicy || s.raw == "" {
		return nil, nil
	}
	return &entities.PlatformSetting{Key: key, Value: s.raw}, nil
}

type memQuotaStore struct {
	access       map[string]entities.TutorAccessProfile
	usage        map[string]*entities.TutorDailyUsage
	speechMisses int
	globalDate   string
}

func newMemQuotaStore() *memQuotaStore {
	return &memQuotaStore{
		access: make(map[string]entities.TutorAccessProfile),
		usage:  make(map[string]*entities.TutorDailyUsage),
	}
}

func (m *memQuotaStore) getOrCreate(userID, dateUTC string) *entities.TutorDailyUsage {
	key := userID + "|" + dateUTC
	u, ok := m.usage[key]
	if !ok {
		u = &entities.TutorDailyUsage{UserID: userID, UsageDate: dateUTC}
		m.usage[key] = u
	}
	return u
}

func (m *memQuotaStore) ResolveStudentAccess(_ context.Context, userID string) (entities.TutorAccessProfile, error) {
	return m.access[userID], nil
}

func (m *memQuotaStore) GetStudentTurnsUsed(_ context.Context, userID, dateUTC string) (int, error) {
	return m.getOrCreate(userID, dateUTC).TurnsUsed, nil
}

func (m *memQuotaStore) usageSummary(userID, dateUTC string) (entities.TutorDailyUsage, entities.TutorDailyUsage) {
	u := *m.getOrCreate(userID, dateUTC)
	var global entities.TutorDailyUsage
	global.UsageDate = dateUTC
	for _, entry := range m.usage {
		if entry.UsageDate == dateUTC {
			global.TurnsUsed += entry.TurnsUsed
			global.ImprovementsUsed += entry.ImprovementsUsed
		}
	}
	global.SpeechUsed = m.speechMisses
	return u, global
}

func (m *memQuotaStore) ReserveTurn(_ context.Context, userID, dateUTC string, tier entities.TutorTierPolicy, policy entities.TutorPolicy) error {
	u, g := m.usageSummary(userID, dateUTC)
	if policy.GlobalDailyTurnsCap > 0 && g.TurnsUsed >= policy.GlobalDailyTurnsCap {
		return ErrGlobalQuotaExhausted
	}
	if u.TurnsUsed >= tier.DailyTurnsLimit {
		return ErrTierQuotaExhausted
	}
	m.getOrCreate(userID, dateUTC).TurnsUsed++
	return nil
}

func (m *memQuotaStore) ReleaseTurn(_ context.Context, userID, dateUTC string) error {
	u := m.getOrCreate(userID, dateUTC)
	if u.TurnsUsed > 0 {
		u.TurnsUsed--
	}
	return nil
}

func (m *memQuotaStore) ReserveSpeech(_ context.Context, userID, dateUTC string, tier entities.TutorTierPolicy, policy entities.TutorPolicy) error {
	if !tier.CloudVoiceEnabled {
		return ErrTTSNativeOnly
	}
	_, g := m.usageSummary(userID, dateUTC)
	if policy.GlobalDailySpeechCap > 0 && g.SpeechUsed >= policy.GlobalDailySpeechCap {
		return ErrGlobalQuotaExhausted
	}
	m.speechMisses++
	return nil
}

func (m *memQuotaStore) ReserveImprovement(_ context.Context, userID, dateUTC string, limit int) error {
	u := m.getOrCreate(userID, dateUTC)
	if u.ImprovementsUsed >= limit {
		return ErrTierQuotaExhausted
	}
	u.ImprovementsUsed++
	return nil
}

type stubProvider struct {
	calls int
}

func (p *stubProvider) Reply(_ context.Context, turn Turn) (Reply, error) {
	p.calls++
	return Reply{
		Message:      "Practice " + turn.Message,
		Correction:   "",
		ResponseLang: LangEnglish,
	}, nil
}

func TestQuotaGuardTurnsAndTierResolution(t *testing.T) {
	pol := entities.DefaultTutorPolicy()
	freeTier := pol.Tiers[entities.TutorTierFree]
	freeTier.DailyTurnsLimit = 2
	freeTier.CustomVoicesEnabled = false
	pol.Tiers[entities.TutorTierFree] = freeTier

	buyerTier := pol.Tiers[entities.TutorTierCourseBuyer]
	buyerTier.DailyTurnsLimit = 10
	pol.Tiers[entities.TutorTierCourseBuyer] = buyerTier

	raw, _ := json.Marshal(pol)
	store := newMemQuotaStore()
	store.access["cls-student"] = entities.TutorAccessProfile{HasPurchasedCourse: true}
	guard := NewQuotaGuard(stubQuotaSettingReader{raw: string(raw)}, store)
	guard.now = func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }

	profiles := stubProfileReader{levels: map[string]string{"free-u": "beginner", "cls-student": "intermediate"}}
	provider := &stubProvider{}
	handler := NewSendTurnHandler(profiles, provider).WithQuotaGuard(guard).WithStarterCache()

	// Turn 1 and 2 consume the free daily turns allowance.
	if _, err := handler.Handle(context.Background(), SendTurnCommand{
		UserID:  "free-u",
		Message: "Hi",
		History: []Message{{Role: AssistantRole, Text: "Hello"}},
	}); err != nil {
		t.Fatalf("free turn 1 failed: %v", err)
	}

	if _, err := handler.Handle(context.Background(), SendTurnCommand{
		UserID:  "free-u",
		Message: "How are you?",
		History: []Message{{Role: AssistantRole, Text: "Hello"}},
	}); err != nil {
		t.Fatalf("free turn 2 failed: %v", err)
	}

	// Turn 3 blocked because the daily turns limit was reached.
	if _, err := handler.Handle(context.Background(), SendTurnCommand{
		UserID:  "free-u",
		Message: "Another",
		History: []Message{{Role: AssistantRole, Text: "Hello"}},
	}); !errors.Is(err, ErrTierQuotaExhausted) {
		t.Fatalf("expected ErrTierQuotaExhausted, got %v", err)
	}

	// Course buyer gets course_buyer tier & higher limits.
	status, err := guard.InspectQuota(context.Background(), "cls-student")
	if err != nil || status.Tier != entities.TutorTierCourseBuyer || status.TurnsRemaining != 10 || !status.VoiceLiveEnabled {
		t.Fatalf("unexpected course_buyer quota status: %+v err=%v", status, err)
	}

	// Free student cannot use custom voices when CustomVoicesEnabled is false.
	if _, err := guard.AuthorizeSpeechRequest(context.Background(), "free-u", "voice-rachel"); !errors.Is(err, ErrVoiceNotAllowed) {
		t.Fatalf("expected ErrVoiceNotAllowed for free custom voice, got %v", err)
	}
}
