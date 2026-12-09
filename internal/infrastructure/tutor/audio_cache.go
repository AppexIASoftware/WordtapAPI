package tutor

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
)

const (
	defaultAudioCacheTTL        = 30 * 24 * time.Hour
	defaultAudioCacheMaxEntries = 512
	defaultAudioCacheMaxBytes   = 200 * 1024 * 1024
)

type audioMemEntry struct {
	key       string
	data      []byte
	ct        string
	expiresAt time.Time
}

type audioInflight struct {
	done chan struct{}
	data []byte
	ct   string
	err  error
}

// AudioCache provides memory LRU + disk persistence + singleflight for tutor MP3 clips.
type AudioCache struct {
	dir           string
	scopeFor      func(lang string) string
	voiceScopeFor func(lang, voiceID string) string
	ttl           time.Duration
	maxEntries   int
	maxDiskBytes int64

	mu    sync.Mutex
	items map[string]*list.Element
	lru   *list.List

	diskMu sync.Mutex

	inMu     sync.Mutex
	inflight map[string]*audioInflight
}

func NewAudioCache(dir string, scopeFor func(lang string) string) *AudioCache {
	cleanDir := strings.TrimSpace(dir)
	if cleanDir != "" {
		if err := os.MkdirAll(cleanDir, 0o750); err != nil {
			cleanDir = ""
		}
	}
	return &AudioCache{
		dir:          cleanDir,
		scopeFor:     scopeFor,
		ttl:          defaultAudioCacheTTL,
		maxEntries:   defaultAudioCacheMaxEntries,
		maxDiskBytes: defaultAudioCacheMaxBytes,
		items:        make(map[string]*list.Element),
		lru:          list.New(),
		inflight:     make(map[string]*audioInflight),
	}
}

func (c *AudioCache) WithVoiceScope(fn func(lang, voiceID string) string) *AudioCache {
	c.voiceScopeFor = fn
	return c
}

func (c *AudioCache) resolveScope(lang, voiceID string) string {
	scope := "default"
	if c.voiceScopeFor != nil {
		if s := strings.TrimSpace(c.voiceScopeFor(lang, voiceID)); s != "" {
			return s
		}
	}
	if c.scopeFor != nil {
		if s := strings.TrimSpace(c.scopeFor(lang)); s != "" {
			scope = s
		}
	}
	return scope
}

func (c *AudioCache) ScopeTag(lang string) string {
	return c.ScopeTagFor(lang, "")
}

func (c *AudioCache) ScopeTagFor(lang, voiceID string) string {
	sum := sha256.Sum256([]byte(c.resolveScope(lang, voiceID)))
	return hex.EncodeToString(sum[:4])
}

func (c *AudioCache) keyFor(req commands.SpeechRequest) string {
	scope := c.resolveScope(req.Lang, req.VoiceID)
	sum := sha256.Sum256([]byte(scope + "|" + req.Lang + "|" + req.Text))
	return hex.EncodeToString(sum[:])
}

func (c *AudioCache) Get(req commands.SpeechRequest) ([]byte, string, bool) {
	key := c.keyFor(req)
	if data, ct, ok := c.getMemory(key); ok {
		return data, ct, true
	}
	if data, ok := c.getDisk(key); ok {
		c.putMemory(key, data, "audio/mpeg")
		return data, "audio/mpeg", true
	}
	return nil, "", false
}

func (c *AudioCache) Do(
	ctx context.Context,
	req commands.SpeechRequest,
	load func(context.Context, commands.SpeechRequest) ([]byte, string, error),
) ([]byte, string, bool, error) {
	if data, ct, ok := c.Get(req); ok {
		return data, ct, true, nil
	}

	key := c.keyFor(req)
	c.inMu.Lock()
	if call, ok := c.inflight[key]; ok {
		c.inMu.Unlock()
		select {
		case <-call.done:
			if call.err != nil {
				return nil, "", false, call.err
			}
			return call.data, call.ct, true, nil
		case <-ctx.Done():
			return nil, "", false, commands.ErrUnavailable
		}
	}
	call := &audioInflight{done: make(chan struct{})}
	c.inflight[key] = call
	c.inMu.Unlock()

	defer func() {
		c.inMu.Lock()
		delete(c.inflight, key)
		c.inMu.Unlock()
		close(call.done)
	}()

	data, ct, err := load(ctx, req)
	if err != nil {
		call.err = err
		return nil, "", false, err
	}
	if len(data) == 0 {
		call.err = commands.ErrUnavailable
		return nil, "", false, commands.ErrUnavailable
	}
	if ct == "" {
		ct = "audio/mpeg"
	}

	c.putMemory(key, data, ct)
	c.putDisk(key, data)
	call.data = data
	call.ct = ct
	return data, ct, false, nil
}

func (c *AudioCache) getMemory(key string) ([]byte, string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	elem, ok := c.items[key]
	if !ok {
		return nil, "", false
	}
	entry := elem.Value.(*audioMemEntry)
	if time.Now().After(entry.expiresAt) {
		c.lru.Remove(elem)
		delete(c.items, key)
		return nil, "", false
	}
	c.lru.MoveToFront(elem)
	return entry.data, entry.ct, true
}

func (c *AudioCache) putMemory(key string, data []byte, ct string) {
	if c.maxEntries <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.items[key]; ok {
		entry := elem.Value.(*audioMemEntry)
		entry.data = data
		entry.ct = ct
		entry.expiresAt = time.Now().Add(c.ttl)
		c.lru.MoveToFront(elem)
		return
	}
	for c.lru.Len() >= c.maxEntries {
		oldest := c.lru.Back()
		if oldest == nil {
			break
		}
		c.lru.Remove(oldest)
		delete(c.items, oldest.Value.(*audioMemEntry).key)
	}
	entry := &audioMemEntry{key: key, data: data, ct: ct, expiresAt: time.Now().Add(c.ttl)}
	c.items[key] = c.lru.PushFront(entry)
}

func (c *AudioCache) diskPath(key string) string {
	return filepath.Join(c.dir, key+".mp3")
}

func (c *AudioCache) getDisk(key string) ([]byte, bool) {
	if c.dir == "" {
		return nil, false
	}
	c.diskMu.Lock()
	defer c.diskMu.Unlock()
	path := c.diskPath(key)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() <= 0 {
		return nil, false
	}
	if time.Since(info.ModTime()) > c.ttl {
		_ = os.Remove(path)
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	return data, true
}

func (c *AudioCache) putDisk(key string, data []byte) {
	if c.dir == "" || len(data) == 0 {
		return
	}
	c.diskMu.Lock()
	defer c.diskMu.Unlock()
	tmp, err := os.CreateTemp(c.dir, key+".tmp-*")
	if err != nil {
		return
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return
	}
	if err := os.Rename(tmpPath, c.diskPath(key)); err != nil {
		_ = os.Remove(tmpPath)
		return
	}
	c.pruneDiskLocked()
}

func (c *AudioCache) pruneDiskLocked() {
	if c.maxDiskBytes <= 0 {
		return
	}
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	type cachedFile struct {
		path    string
		size    int64
		modTime time.Time
	}
	var files []cachedFile
	var total int64
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".mp3") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		if time.Since(info.ModTime()) > c.ttl {
			_ = os.Remove(filepath.Join(c.dir, entry.Name()))
			continue
		}
		total += info.Size()
		files = append(files, cachedFile{
			path:    filepath.Join(c.dir, entry.Name()),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
	}
	if total <= c.maxDiskBytes {
		return
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime.Before(files[j].modTime)
	})
	for _, f := range files {
		if total <= c.maxDiskBytes {
			break
		}
		if err := os.Remove(f.path); err == nil || errors.Is(err, os.ErrNotExist) {
			total -= f.size
		}
	}
}
