package commands

import (
	"context"
	"time"
	"unicode/utf8"
)

const (
	welcomeCacheTTL    = 24 * time.Hour
	welcomeMaxEntries  = 128
	welcomeInitMessage = "Inicia la sesión con un saludo cálido en español adaptado al nivel del estudiante y al tema si existe."
)

type WelcomeCommand struct {
	UserID string `json:"-"`
	Topic  string `json:"topic"`
}

// WelcomeHandler generates and caches an intuitive opening prompt by level and topic.
type WelcomeHandler struct {
	profiles ProfileReader
	provider Provider
	budget   *DailyBudget
	cache    *replyCache
}

func NewWelcomeHandler(profiles ProfileReader, provider Provider, budget *DailyBudget) *WelcomeHandler {
	return &WelcomeHandler{
		profiles: profiles,
		provider: provider,
		budget:   budget,
		cache:    newReplyCache(welcomeCacheTTL, welcomeMaxEntries),
	}
}

func (h *WelcomeHandler) Handle(ctx context.Context, cmd WelcomeCommand) (Reply, error) {
	topic := normalizeTopic(cmd.Topic)
	if cmd.UserID == "" || utf8.RuneCountInString(topic) > MaxTopicRunes {
		return Reply{}, ErrInvalidTurn
	}
	if h.provider == nil || ctx.Err() != nil {
		return Reply{}, ErrUnavailable
	}
	profile, err := h.profiles.FindByID(ctx, cmd.UserID)
	if err != nil || profile == nil {
		return Reply{}, ErrUnavailable
	}
	level := resolveLearningLevel(profile.LearningLevel)
	cacheKey := level + "|" + normalizeCacheText(topic)
	return h.cache.do(ctx, cacheKey, func(callCtx context.Context) (Reply, error) {
		if !h.budget.allow(cmd.UserID) {
			return Reply{}, ErrBudget
		}
		reply, callErr := h.provider.Reply(callCtx, Turn{
			Level:   level,
			Topic:   topic,
			Message: welcomeInitMessage,
			Init:    true,
		})
		if callErr != nil {
			return Reply{}, ErrUnavailable
		}
		return reply, nil
	})
}
