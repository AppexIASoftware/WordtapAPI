package tutor

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
)

func TestAudioCachePersistsAcrossRestartsAndDeduplicatesConcurrent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "audio")
	scope := func(lang string) string { return "eleven_flash_v2_5|v-" + lang }
	cache1 := NewAudioCache(dir, scope)

	var loads atomic.Int32
	started := make(chan struct{}, 2)
	release := make(chan struct{})

	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			data, ct, _, err := cache1.Do(context.Background(), commands.SpeechRequest{Text: "Welcome!", Lang: "en"}, func(_ context.Context, _ commands.SpeechRequest) ([]byte, string, error) {
				loads.Add(1)
				started <- struct{}{}
				<-release
				return []byte("MP3BYTES"), "audio/mpeg", nil
			})
			if err != nil || ct != "audio/mpeg" || string(data) != "MP3BYTES" {
				t.Errorf("concurrent load failed: data=%q ct=%s err=%v", data, ct, err)
			}
		}()
	}
	<-started
	time.Sleep(15 * time.Millisecond)
	close(release)
	wg.Wait()

	if loads.Load() != 1 {
		t.Fatalf("expected 1 singleflight load, got %d", loads.Load())
	}

	// Simulate process restart with empty in-memory LRU.
	cache2 := NewAudioCache(dir, scope)
	data, ct, ok := cache2.Get(commands.SpeechRequest{Text: "Welcome!", Lang: "en"})
	if !ok || ct != "audio/mpeg" || string(data) != "MP3BYTES" {
		t.Fatalf("disk persistence miss after restart: ok=%v ct=%s data=%q", ok, ct, data)
	}

	// Changing voice scope misses cleanly.
	cacheOtherVoice := NewAudioCache(dir, func(lang string) string { return "eleven_flash_v2_5|other-" + lang })
	if _, _, ok := cacheOtherVoice.Get(commands.SpeechRequest{Text: "Welcome!", Lang: "en"}); ok {
		t.Fatal("expected cache miss when voice scope changes")
	}
}

func TestAudioCachePrunesDiskBudgetAndExpiresTTL(t *testing.T) {
	dir := t.TempDir()
	cache := NewAudioCache(dir, nil)
	cache.maxEntries = 1
	cache.maxDiskBytes = 10

	_, _, _, err := cache.Do(context.Background(), commands.SpeechRequest{Text: "One", Lang: "en"}, func(_ context.Context, _ commands.SpeechRequest) ([]byte, string, error) {
		return []byte("12345678"), "audio/mpeg", nil
	})
	if err != nil {
		t.Fatalf("first store failed: %v", err)
	}
	time.Sleep(15 * time.Millisecond)
	_, _, _, err = cache.Do(context.Background(), commands.SpeechRequest{Text: "Two", Lang: "en"}, func(_ context.Context, _ commands.SpeechRequest) ([]byte, string, error) {
		return []byte("abcdefgh"), "audio/mpeg", nil
	})
	if err != nil {
		t.Fatalf("second store failed: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir failed: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected disk LRU prune to keep 1 mp3 under 10 bytes, got %d files", len(entries))
	}

	cache.ttl = 40 * time.Millisecond
	_, _, _, err = cache.Do(context.Background(), commands.SpeechRequest{Text: "Three", Lang: "en"}, func(_ context.Context, _ commands.SpeechRequest) ([]byte, string, error) {
		return []byte("zzzzzzzz"), "audio/mpeg", nil
	})
	if err != nil {
		t.Fatalf("third store failed: %v", err)
	}
	time.Sleep(60 * time.Millisecond)
	if _, _, ok := cache.Get(commands.SpeechRequest{Text: "Three", Lang: "en"}); ok {
		t.Fatal("expected entry to expire after TTL")
	}
}
