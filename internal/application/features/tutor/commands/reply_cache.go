package commands

import (
	"container/list"
	"context"
	"strings"
	"sync"
	"time"
)

type cacheEntry struct {
	key       string
	reply     Reply
	expiresAt time.Time
}

type cacheInflight struct {
	done  chan struct{}
	reply Reply
	err   error
}

type replyCache struct {
	ttl        time.Duration
	maxEntries int

	mu       sync.Mutex
	cache    map[string]*list.Element
	lru      *list.List
	inMu     sync.Mutex
	inflight map[string]*cacheInflight
}

func newReplyCache(ttl time.Duration, maxEntries int) *replyCache {
	return &replyCache{
		ttl:        ttl,
		maxEntries: maxEntries,
		cache:      make(map[string]*list.Element),
		lru:        list.New(),
		inflight:   make(map[string]*cacheInflight),
	}
}

func normalizeCacheText(raw string) string {
	return strings.ToLower(strings.Join(strings.Fields(raw), " "))
}

func (c *replyCache) setTTL(ttl time.Duration) {
	if ttl <= 0 {
		return
	}
	c.mu.Lock()
	c.ttl = ttl
	c.mu.Unlock()
}

func (c *replyCache) get(key string) (Reply, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	elem, ok := c.cache[key]
	if !ok {
		return Reply{}, false
	}
	entry := elem.Value.(*cacheEntry)
	if time.Now().After(entry.expiresAt) {
		c.lru.Remove(elem)
		delete(c.cache, key)
		return Reply{}, false
	}
	c.lru.MoveToFront(elem)
	return entry.reply, true
}

func (c *replyCache) put(key string, reply Reply) {
	if c.maxEntries <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.cache[key]; ok {
		entry := elem.Value.(*cacheEntry)
		entry.reply = reply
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
		delete(c.cache, oldest.Value.(*cacheEntry).key)
	}
	entry := &cacheEntry{key: key, reply: reply, expiresAt: time.Now().Add(c.ttl)}
	c.cache[key] = c.lru.PushFront(entry)
}

func (c *replyCache) do(ctx context.Context, key string, load func(context.Context) (Reply, error)) (Reply, error) {
	if cached, ok := c.get(key); ok {
		return cached, nil
	}

	c.inMu.Lock()
	if call, ok := c.inflight[key]; ok {
		c.inMu.Unlock()
		select {
		case <-call.done:
			return call.reply, call.err
		case <-ctx.Done():
			return Reply{}, ErrUnavailable
		}
	}
	call := &cacheInflight{done: make(chan struct{})}
	c.inflight[key] = call
	c.inMu.Unlock()

	defer func() {
		c.inMu.Lock()
		delete(c.inflight, key)
		c.inMu.Unlock()
		close(call.done)
	}()

	reply, err := load(ctx)
	if err != nil {
		call.err = err
		return Reply{}, err
	}
	c.put(key, reply)
	call.reply = reply
	return reply, nil
}
