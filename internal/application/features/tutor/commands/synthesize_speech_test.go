package commands

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type stubSpeechSynth struct {
	calls   atomic.Int32
	started chan struct{}
	release chan struct{}
	err     error
}

func (s *stubSpeechSynth) Synthesize(_ context.Context, req SpeechRequest) (SpeechAudio, error) {
	s.calls.Add(1)
	if s.started != nil {
		select {
		case s.started <- struct{}{}:
		default:
		}
	}
	if s.release != nil {
		<-s.release
	}
	if s.err != nil {
		return SpeechAudio{}, s.err
	}
	return SpeechAudio{
		Data:        []byte("MP3:" + req.Lang + ":" + req.Text),
		ContentType: "audio/mpeg",
	}, nil
}

type memSpeechCache struct {
	mu       sync.Mutex
	entries  map[string][]byte
	inflight map[string]*memFlight
}

type memFlight struct {
	done chan struct{}
	data []byte
	err  error
}

func newMemSpeechCache() *memSpeechCache {
	return &memSpeechCache{
		entries:  make(map[string][]byte),
		inflight: make(map[string]*memFlight),
	}
}

func (c *memSpeechCache) Get(req SpeechRequest) ([]byte, string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	data, ok := c.entries[req.Lang+"|"+req.Text]
	return data, "audio/mpeg", ok
}

func (c *memSpeechCache) Do(ctx context.Context, req SpeechRequest, load func(context.Context, SpeechRequest) ([]byte, string, error)) ([]byte, string, bool, error) {
	key := req.Lang + "|" + req.Text
	c.mu.Lock()
	if data, ok := c.entries[key]; ok {
		c.mu.Unlock()
		return data, "audio/mpeg", true, nil
	}
	if call, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		<-call.done
		return call.data, "audio/mpeg", call.err == nil, call.err
	}
	call := &memFlight{done: make(chan struct{})}
	c.inflight[key] = call
	c.mu.Unlock()

	data, ct, err := load(ctx, req)
	c.mu.Lock()
	if err == nil {
		c.entries[key] = data
	}
	call.data = data
	call.err = err
	delete(c.inflight, key)
	close(call.done)
	c.mu.Unlock()
	if err != nil {
		return nil, "", false, err
	}
	return data, ct, false, nil
}

func TestSynthesizeSpeechValidationAndCacheBypassOnHit(t *testing.T) {
	synth := &stubSpeechSynth{}
	cache := newMemSpeechCache()
	handler := NewSynthesizeSpeechHandler(synth, cache).WithQuotaGuard(NewQuotaGuard(nil, nil))

	for _, cmd := range []SynthesizeSpeechCommand{
		{UserID: "", Text: "Hello", Lang: "en"},
		{UserID: "u1", Text: "   ", Lang: "en"},
		{UserID: "u1", Text: strings.Repeat("x", MaxMessageRunes+1), Lang: "en"},
		{UserID: "u1", Text: "Hello", Lang: "fr"},
	} {
		if _, err := handler.Handle(context.Background(), cmd); !errors.Is(err, ErrInvalidTurn) {
			t.Fatalf("expected ErrInvalidTurn for %+v, got %v", cmd, err)
		}
	}

	first, err := handler.Handle(context.Background(), SynthesizeSpeechCommand{UserID: "u1", Text: "  Hello   world! ", Lang: ""})
	if err != nil || first.Cached || string(first.Data) != "MP3:en:Hello world!" {
		t.Fatalf("first call unexpected: out=%+v err=%v", first, err)
	}

	// Normalized text hits cache without a new synthesis.
	second, err := handler.Handle(context.Background(), SynthesizeSpeechCommand{UserID: "u1", Text: "Hello world!", Lang: "en"})
	if err != nil || !second.Cached || string(second.Data) != "MP3:en:Hello world!" {
		t.Fatalf("cached repeat unexpected: out=%+v err=%v", second, err)
	}

	// Uncached text synthesizes again (quota store is nil here, so misses are allowed).
	if out, err := handler.Handle(context.Background(), SynthesizeSpeechCommand{UserID: "u1", Text: "New text", Lang: "en"}); err != nil || out.Cached || string(out.Data) != "MP3:en:New text" {
		t.Fatalf("uncached miss unexpected: out=%+v err=%v", out, err)
	}
	if synth.calls.Load() != 2 {
		t.Fatalf("expected 2 synth calls, got %d", synth.calls.Load())
	}

	// Without a quota guard, a cache miss fails closed without synthesizing.
	unguarded := NewSynthesizeSpeechHandler(synth, newMemSpeechCache())
	if _, err := unguarded.Handle(context.Background(), SynthesizeSpeechCommand{UserID: "u1", Text: "Another text", Lang: "en"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable without quota guard, got %v", err)
	}
	if synth.calls.Load() != 2 {
		t.Fatalf("synth must not be called without quota, calls=%d", synth.calls.Load())
	}
}

func TestSynthesizeSpeechDeduplicatesInFlightAndHandlesUnavailable(t *testing.T) {
	disabled := NewSynthesizeSpeechHandler(nil, newMemSpeechCache()).WithQuotaGuard(NewQuotaGuard(nil, nil))
	if _, err := disabled.Handle(context.Background(), SynthesizeSpeechCommand{UserID: "u1", Text: "Hi"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable when synth is nil, got %v", err)
	}

	synth := &stubSpeechSynth{
		started: make(chan struct{}, 2),
		release: make(chan struct{}),
	}
	cache := newMemSpeechCache()
	handler := NewSynthesizeSpeechHandler(synth, cache).WithQuotaGuard(NewQuotaGuard(nil, nil))

	var wg sync.WaitGroup
	outs := make([]SpeechAudio, 2)
	errs := make([]error, 2)
	for i := range outs {
		wg.Add(1)
		go func(idx int, text string) {
			defer wg.Done()
			outs[idx], errs[idx] = handler.Handle(context.Background(), SynthesizeSpeechCommand{UserID: "u1", Text: text, Lang: "es"})
		}(i, []string{"Hola   clase", "Hola clase"}[i])
	}
	<-synth.started
	close(synth.release)
	wg.Wait()

	for i := range outs {
		if errs[i] != nil || string(outs[i].Data) != "MP3:es:Hola clase" {
			t.Fatalf("out[%d]=%+v err=%v", i, outs[i], errs[i])
		}
	}
	if synth.calls.Load() != 1 {
		t.Fatalf("expected 1 singleflight call, got %d", synth.calls.Load())
	}
}
