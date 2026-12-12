package commands

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

type stubProfileReader struct {
	levels map[string]string
}

func (r stubProfileReader) FindByID(_ context.Context, id string) (*entities.User, error) {
	level, ok := r.levels[id]
	if !ok {
		return nil, errors.New("missing user")
	}
	return &entities.User{LearningLevel: level}, nil
}

type stubWelcomeProvider struct {
	calls   atomic.Int32
	started chan struct{}
	release chan struct{}
	err     error
}

func (p *stubWelcomeProvider) Reply(_ context.Context, turn Turn) (Reply, error) {
	p.calls.Add(1)
	if p.started != nil {
		select {
		case p.started <- struct{}{}:
		default:
		}
	}
	if p.release != nil {
		<-p.release
	}
	if p.err != nil {
		return Reply{}, p.err
	}
	return Reply{
		Message:      "Welcome (" + turn.Level + "): " + turn.Topic,
		Correction:   "",
		ResponseLang: LangEnglish,
	}, nil
}

func TestWelcomeCachesByNormalizedTopicAndDeduplicatesInFlight(t *testing.T) {
	profiles := stubProfileReader{levels: map[string]string{
		"u1": "intermediate",
		"u2": "intermediate",
		"u3": "advanced",
	}}
	provider := &stubWelcomeProvider{
		started: make(chan struct{}, 4),
		release: make(chan struct{}),
	}
	handler := NewWelcomeHandler(profiles, provider).WithQuotaGuard(NewQuotaGuard(nil, nil))

	var wg sync.WaitGroup
	results := make([]Reply, 2)
	errs := make([]error, 2)

	for i, req := range []WelcomeCommand{
		{UserID: "u1", Topic: "  Job   Interview  "},
		{UserID: "u2", Topic: "job interview"},
	} {
		wg.Add(1)
		go func(idx int, cmd WelcomeCommand) {
			defer wg.Done()
			results[idx], errs[idx] = handler.Handle(context.Background(), cmd)
		}(i, req)
	}

	<-provider.started
	time.Sleep(15 * time.Millisecond)
	close(provider.release)
	wg.Wait()

	wantCached := results[0]
	if !strings.EqualFold(wantCached.Message, "Welcome (intermediate): Job Interview") {
		t.Fatalf("unexpected concurrent message: %+v", wantCached)
	}
	for i := range results {
		if errs[i] != nil || results[i] != wantCached {
			t.Fatalf("concurrent[%d] reply=%+v err=%v", i, results[i], errs[i])
		}
	}
	if got := provider.calls.Load(); got != 1 {
		t.Fatalf("expected 1 singleflight call, got %d", got)
	}

	// Cache hit should avoid another provider call.
	cached, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u2", Topic: "JOB interview"})
	if err != nil || cached != wantCached || provider.calls.Load() != 1 {
		t.Fatalf("cache hit failed: reply=%+v err=%v calls=%d", cached, err, provider.calls.Load())
	}

	// Different level gets its own welcome.
	adv, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u3", Topic: "job interview"})
	if err != nil || adv.Message != "Welcome (advanced): job interview" || provider.calls.Load() != 2 {
		t.Fatalf("level miss failed: reply=%+v err=%v calls=%d", adv, err, provider.calls.Load())
	}
}

func TestWelcomeEvictsLRUAndRefreshesExpiredEntries(t *testing.T) {
	profiles := stubProfileReader{levels: map[string]string{"u1": "beginner"}}
	provider := &stubWelcomeProvider{}
	handler := NewWelcomeHandler(profiles, provider).WithQuotaGuard(NewQuotaGuard(nil, nil))
	handler.cache.ttl = 25 * time.Millisecond
	handler.cache.maxEntries = 2

	if _, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u1", Topic: "t1"}); err != nil {
		t.Fatalf("t1 failed: %v", err)
	}
	if _, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u1", Topic: "t2"}); err != nil {
		t.Fatalf("t2 failed: %v", err)
	}
	// Touch t1 so t2 becomes least recently used.
	if _, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u1", Topic: "t1"}); err != nil {
		t.Fatalf("t1 touch failed: %v", err)
	}
	if _, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u1", Topic: "t3"}); err != nil {
		t.Fatalf("t3 failed: %v", err)
	}
	if got := provider.calls.Load(); got != 3 {
		t.Fatalf("expected 3 calls before eviction check, got %d", got)
	}

	// t1 stays warm, t2 was evicted.
	if _, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u1", Topic: "t1"}); err != nil {
		t.Fatalf("t1 warm check failed: %v", err)
	}
	if got := provider.calls.Load(); got != 3 {
		t.Fatalf("expected t1 cache hit, got calls=%d", got)
	}
	if _, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u1", Topic: "t2"}); err != nil {
		t.Fatalf("t2 reload failed: %v", err)
	}
	if got := provider.calls.Load(); got != 4 {
		t.Fatalf("expected t2 miss after eviction, got calls=%d", got)
	}

	// Expire the t2 entry directly: the quota policy TTL (24h) is reapplied on every
	// request, so waiting for the test TTL would never expire it.
	handler.cache.mu.Lock()
	if elem, ok := handler.cache.cache["beginner|t2"]; ok {
		elem.Value.(*cacheEntry).expiresAt = time.Now().Add(-time.Second)
	}
	handler.cache.mu.Unlock()
	if _, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u1", Topic: "t2"}); err != nil {
		t.Fatalf("t2 expired reload failed: %v", err)
	}
	if got := provider.calls.Load(); got != 5 {
		t.Fatalf("expected t2 miss after TTL expiration, got calls=%d", got)
	}
}

func TestWelcomeValidatesInputAndRequiresQuotaOnMiss(t *testing.T) {
	profiles := stubProfileReader{levels: map[string]string{"u1": "beginner"}}
	provider := &stubWelcomeProvider{}
	handler := NewWelcomeHandler(profiles, provider).WithQuotaGuard(NewQuotaGuard(nil, nil))

	if _, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "", Topic: "Travel"}); !errors.Is(err, ErrInvalidTurn) {
		t.Fatalf("expected ErrInvalidTurn for empty user, got %v", err)
	}
	tooLong := strings.Repeat("a", MaxTopicRunes+1)
	if _, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u1", Topic: tooLong}); !errors.Is(err, ErrInvalidTurn) {
		t.Fatalf("expected ErrInvalidTurn for long topic, got %v", err)
	}
	if _, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u1", Topic: "Travel"}); err != nil {
		t.Fatalf("initial miss failed: %v", err)
	}
	if _, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u1", Topic: "Travel"}); err != nil {
		t.Fatalf("cached repeat should bypass quota reservation, got %v", err)
	}
	if got := provider.calls.Load(); got != 1 {
		t.Fatalf("expected 1 provider call, got %d", got)
	}

	// Without a quota guard the handler fails closed on a cache miss.
	unguarded := NewWelcomeHandler(profiles, provider)
	if _, err := unguarded.Handle(context.Background(), WelcomeCommand{UserID: "u1", Topic: "Food"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable without quota guard, got %v", err)
	}
	if got := provider.calls.Load(); got != 1 {
		t.Fatalf("provider must not be called without quota, calls=%d", got)
	}
}

func TestWelcomeGreetingDoesNotReserveTurn(t *testing.T) {
	profiles := stubProfileReader{levels: map[string]string{"u1": "beginner"}}
	provider := &stubWelcomeProvider{}
	store := newMemQuotaStore()
	handler := NewWelcomeHandler(profiles, provider).WithQuotaGuard(NewQuotaGuard(stubQuotaSettingReader{}, store))

	if _, err := handler.Handle(context.Background(), WelcomeCommand{UserID: "u1", Topic: "Travel"}); err != nil {
		t.Fatalf("welcome failed: %v", err)
	}
	today := time.Now().UTC().Format("2006-01-02")
	if used, _ := store.GetStudentTurnsUsed(context.Background(), "u1", today); used != 0 {
		t.Fatalf("expected greeting to be free, used=%d", used)
	}
}
