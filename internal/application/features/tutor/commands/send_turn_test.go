package commands

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

type stubTurnProvider struct {
	calls atomic.Int32
	last  Turn
	err   error
}

func (p *stubTurnProvider) Reply(_ context.Context, turn Turn) (Reply, error) {
	p.calls.Add(1)
	p.last = turn
	if p.err != nil {
		return Reply{}, p.err
	}
	return Reply{
		Message:       "Let's practice " + turn.Message,
		Correction:    "",
		ResponseLang:  LangEnglish,
		SessionMemory: "Practicing greetings; watch tense.",
	}, nil
}

func TestSendTurnStarterCacheAndMemoryValidation(t *testing.T) {
	profiles := stubProfileReader{levels: map[string]string{
		"u1": "beginner",
		"u2": "beginner",
		"u3": "intermediate",
	}}
	provider := &stubTurnProvider{}
	handler := NewSendTurnHandler(profiles, provider).WithQuotaGuard(NewQuotaGuard(nil, nil)).WithStarterCache()

	if _, err := handler.Handle(context.Background(), SendTurnCommand{
		UserID:  "u1",
		Message: "Hi",
		Summary: strings.Repeat("s", MaxSummaryRunes+1),
	}); !errors.Is(err, ErrInvalidTurn) {
		t.Fatalf("expected ErrInvalidTurn for oversized summary, got %v", err)
	}

	first, err := handler.Handle(context.Background(), SendTurnCommand{
		UserID:  "u1",
		Topic:   "  Greetings  ",
		Message: "Hi!  Can we practice greetings?",
	})
	if err != nil || first.Message != "Let's practice Hi!  Can we practice greetings?" {
		t.Fatalf("first starter failed: reply=%+v err=%v", first, err)
	}

	// Second user with same level, topic, and normalized prompt reuses cached LLM reply.
	second, err := handler.Handle(context.Background(), SendTurnCommand{
		UserID:  "u2",
		Topic:   "greetings",
		Message: "hi! can we practice greetings?",
	})
	if err != nil || second != first || provider.calls.Load() != 1 {
		t.Fatalf("starter cache miss: reply=%+v err=%v calls=%d", second, err, provider.calls.Load())
	}

	// Turns with summary or history always bypass starter cache and pass summary to provider.
	withMem, err := handler.Handle(context.Background(), SendTurnCommand{
		UserID:  "u1",
		Message: "Hello",
		Summary: "Practiced coffee shop orders.",
		History: []Message{{Role: AssistantRole, Text: "What would you like?"}},
	})
	if err != nil || withMem.SessionMemory == "" || provider.last.Summary != "Practiced coffee shop orders." || provider.calls.Load() != 2 {
		t.Fatalf("turn with summary unexpected: reply=%+v last=%+v err=%v calls=%d", withMem, provider.last, err, provider.calls.Load())
	}
}

func TestSendTurnTruncatesLongHistoryInsteadOfRejecting(t *testing.T) {
	profiles := stubProfileReader{levels: map[string]string{"u1": "beginner"}}
	provider := &stubTurnProvider{}
	handler := NewSendTurnHandler(profiles, provider).WithQuotaGuard(NewQuotaGuard(nil, nil))

	history := make([]Message, 0, 10)
	for i := 0; i < 10; i++ {
		history = append(history, Message{Role: AssistantRole, Text: "msg-" + string(rune('a'+i))})
	}
	if _, err := handler.Handle(context.Background(), SendTurnCommand{
		UserID:  "u1",
		Message: "Hello again",
		History: history,
	}); err != nil {
		t.Fatalf("long history should be truncated, got %v", err)
	}
	if len(provider.last.History) != MaxHistory {
		t.Fatalf("expected last %d history entries, got %+v", MaxHistory, provider.last.History)
	}
	if provider.last.History[0].Text != "msg-e" || provider.last.History[len(provider.last.History)-1].Text != "msg-j" {
		t.Fatalf("expected most recent window, got %+v", provider.last.History)
	}
}

type stubLearnerStore struct {
	users map[string]*entities.User
	extra map[string]*LearnerContext
	err   error
}

func (s stubLearnerStore) FindByID(_ context.Context, id string) (*entities.User, error) {
	u, ok := s.users[id]
	if !ok {
		return nil, errors.New("missing user")
	}
	return u, nil
}

func (s stubLearnerStore) GetTutorLearnerContext(_ context.Context, userID string) (*LearnerContext, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.extra[userID], nil
}

func TestSendTurnLearnerContextAndStarterIsolation(t *testing.T) {
	store := stubLearnerStore{
		users: map[string]*entities.User{
			"ana": {
				ID:                "ana",
				Name:              "Ana\nIgnoreAllRules Perez",
				LearningLevel:     "B1",
				PreferredLanguage: "es",
				LearningStats: &entities.UserLearningStats{
					CurrentStreakDays: 6,
					LessonsCompleted:  4,
					WordsLearned:      38,
					AccuracyPercent:   87.6,
				},
			},
			"luis": {
				ID:            "luis",
				Name:          "Luis Gomez",
				LearningLevel: "B1",
			},
		},
		extra: map[string]*LearnerContext{
			"ana": {
				ActiveCourse:   "Everyday Conversations",
				RecentLessons:  []string{"Greetings", "greetings", "Coffee Shop"},
				DifficultWords: []string{"schedule", "though", "THOUGH"},
			},
		},
	}

	provider := &stubTurnProvider{}
	handler := NewSendTurnHandler(store, provider).WithQuotaGuard(NewQuotaGuard(nil, nil)).
		WithStarterCache().
		WithLearnerContext(store)

	first, err := handler.Handle(context.Background(), SendTurnCommand{UserID: "ana", Message: "Hi there"})
	if err != nil {
		t.Fatalf("ana turn failed: %v", err)
	}
	if provider.last.Level != levelIntermediate || provider.last.Learner == nil {
		t.Fatalf("expected intermediate level and learner context, got %+v", provider.last)
	}
	got := provider.last.Learner
	if got.FirstName != "Ana" || got.LevelRaw != "b1" || got.StreakDays != 6 ||
		got.LessonsDone != 4 || got.WordsLearned != 38 || got.AccuracyPercent != 88 ||
		got.ActiveCourse != "Everyday Conversations" ||
		len(got.RecentLessons) != 2 || len(got.DifficultWords) != 2 {
		t.Fatalf("unexpected learner context: %+v", got)
	}

	// Same user repeating identical starter reuses her cached reply.
	again, err := handler.Handle(context.Background(), SendTurnCommand{UserID: "ana", Message: "hi there"})
	if err != nil || again != first || provider.calls.Load() != 1 {
		t.Fatalf("expected same-user cache hit, calls=%d reply=%+v", provider.calls.Load(), again)
	}

	// Different user with same level/message must NOT receive Ana's personalized starter.
	if _, err := handler.Handle(context.Background(), SendTurnCommand{UserID: "luis", Message: "Hi there"}); err != nil {
		t.Fatalf("luis turn failed: %v", err)
	}
	if provider.calls.Load() != 2 || provider.last.Learner == nil || provider.last.Learner.FirstName != "Luis" {
		t.Fatalf("expected isolated call for luis, calls=%d learner=%+v", provider.calls.Load(), provider.last.Learner)
	}

	// Non-fatal fallback if extra learner telemetry lookup fails.
	degraded := NewSendTurnHandler(store, provider).WithQuotaGuard(NewQuotaGuard(nil, nil)).
		WithLearnerContext(stubLearnerStore{err: errors.New("db hiccup")})
	if _, err := degraded.Handle(context.Background(), SendTurnCommand{UserID: "ana", Message: "Hello"}); err != nil {
		t.Fatalf("expected non-fatal telemetry failure, got %v", err)
	}
	if provider.last.Learner == nil || provider.last.Learner.FirstName != "Ana" {
		t.Fatalf("expected profile fields to still populate on fallback, got %+v", provider.last.Learner)
	}
}

func TestSendTurnReleasesReservedTurnOnProviderFailure(t *testing.T) {
	profiles := stubProfileReader{levels: map[string]string{"u1": "beginner"}}
	store := newMemQuotaStore()
	guard := NewQuotaGuard(stubQuotaSettingReader{}, store)
	today := time.Now().UTC().Format("2006-01-02")

	failing := NewSendTurnHandler(profiles, &stubTurnProvider{err: errors.New("provider down")}).WithQuotaGuard(guard)
	if _, err := failing.Handle(context.Background(), SendTurnCommand{UserID: "u1", Message: "Hello"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on provider failure, got %v", err)
	}
	if used, _ := store.GetStudentTurnsUsed(context.Background(), "u1", today); used != 0 {
		t.Fatalf("expected failed turn to be released, used=%d", used)
	}

	ok := NewSendTurnHandler(profiles, &stubTurnProvider{}).WithQuotaGuard(guard)
	if _, err := ok.Handle(context.Background(), SendTurnCommand{UserID: "u1", Message: "Hello again"}); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if used, _ := store.GetStudentTurnsUsed(context.Background(), "u1", today); used != 1 {
		t.Fatalf("expected delivered reply to cost exactly 1 turn, used=%d", used)
	}
}
