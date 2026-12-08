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
	quota    *QuotaGuard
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

func (h *WelcomeHandler) WithQuotaGuard(quota *QuotaGuard) *WelcomeHandler {
	h.quota = quota
	return h
}

func (h *WelcomeHandler) Handle(ctx context.Context, cmd WelcomeCommand) (Reply, error) {
	topic := normalizeTopic(cmd.Topic)
	if cmd.UserID == "" || utf8.RuneCountInString(topic) > MaxTopicRunes {
		return Reply{}, ErrInvalidTurn
	}
	if h.provider == nil || ctx.Err() != nil {
		return Reply{}, ErrUnavailable
	}
	hasQuota := h.quota != nil
	var resolved ResolvedTutorAccess
	if hasQuota {
		var err error
		resolved, err = h.quota.ResolveAccess(ctx, cmd.UserID)
		if err != nil {
			return Reply{}, ErrUnavailable
		}
		if !resolved.Tier.Enabled {
			return Reply{}, ErrTierDisabled
		}
		if resolved.Policy.CacheTTLHours > 0 {
			h.cache.setTTL(time.Duration(resolved.Policy.CacheTTLHours) * time.Hour)
		}
	}
	profile, err := h.profiles.FindByID(ctx, cmd.UserID)
	if err != nil || profile == nil {
		return Reply{}, ErrUnavailable
	}
	level := resolveLearningLevel(profile.LearningLevel)
	cacheKey := level + "|" + normalizeCacheText(topic)
	return h.cache.do(ctx, cacheKey, func(callCtx context.Context) (Reply, error) {
		var maxOut int
		if hasQuota {
			res, authErr := h.quota.AuthorizeAndReserveTurn(callCtx, cmd.UserID)
			if authErr != nil {
				return Reply{}, authErr
			}
			resolved = res
			maxOut = res.Policy.MaxOutputTokens
		} else if h.budget != nil && !h.budget.allow(cmd.UserID) {
			return Reply{}, ErrBudget
		}
		reply, callErr := h.provider.Reply(callCtx, Turn{
			Level:           level,
			Topic:           topic,
			Message:         welcomeInitMessage,
			Init:            true,
			MaxOutputTokens: maxOut,
		})
		if callErr != nil {
			return Reply{}, ErrUnavailable
		}
		if hasQuota {
			h.quota.RecordTurnTokens(callCtx, resolved, cmd.UserID, reply.Usage, utf8.RuneCountInString(topic)+utf8.RuneCountInString(welcomeInitMessage), reply)
		}
		return reply, nil
	})
}
