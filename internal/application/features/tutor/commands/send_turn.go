package commands

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

const (
	MaxTopicRunes   = 100
	MaxMessageRunes = 800
	MaxSummaryRunes = 280
	MaxHistory      = 6

	starterCacheTTL   = 24 * time.Hour
	starterMaxEntries = 128

	LearnerRole   = "user"
	AssistantRole = "assistant"

	LangEnglish = "en"
	LangSpanish = "es"

	levelBeginner     = "beginner"
	levelIntermediate = "intermediate"
	levelAdvanced     = "advanced"
)

var (
	ErrInvalidTurn = errors.New("invalid tutor turn")
	ErrBudget      = errors.New("tutor budget exhausted")
	ErrUnavailable = errors.New("tutor unavailable")
)

type Message struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type SendTurnCommand struct {
	UserID  string    `json:"-"`
	Topic   string    `json:"topic"`
	Message string    `json:"message"`
	Summary string    `json:"summary"`
	History []Message `json:"history"`
}

type Turn struct {
	Level   string          `json:"level"`
	Topic   string          `json:"topic"`
	Message string          `json:"message"`
	Summary string          `json:"summary,omitempty"`
	History []Message       `json:"history"`
	Learner *LearnerContext `json:"learner,omitempty"`
	Init    bool            `json:"init,omitempty"`
}

type Reply struct {
	Message       string `json:"message"`
	Correction    string `json:"correction"`
	ResponseLang  string `json:"response_lang"`
	SessionMemory string `json:"session_memory,omitempty"`
}

type Provider interface {
	Reply(ctx context.Context, turn Turn) (Reply, error)
}

type ProfileReader interface {
	FindByID(ctx context.Context, id string) (*entities.User, error)
}

type LearnerContextReader interface {
	GetTutorLearnerContext(ctx context.Context, userID string) (*LearnerContext, error)
}

type SendTurnHandler struct {
	profiles     ProfileReader
	learnerCtx   LearnerContextReader
	provider     Provider
	budget       *DailyBudget
	starterCache *replyCache
}

func NewSendTurnHandler(profiles ProfileReader, provider Provider, budget *DailyBudget) *SendTurnHandler {
	return &SendTurnHandler{profiles: profiles, provider: provider, budget: budget}
}

func (h *SendTurnHandler) WithStarterCache() *SendTurnHandler {
	h.starterCache = newReplyCache(starterCacheTTL, starterMaxEntries)
	return h
}

func (h *SendTurnHandler) WithLearnerContext(reader LearnerContextReader) *SendTurnHandler {
	h.learnerCtx = reader
	return h
}

func (h *SendTurnHandler) Handle(ctx context.Context, cmd SendTurnCommand) (Reply, error) {
	turn, err := validateTurn(cmd)
	if err != nil {
		return Reply{}, err
	}
	if h.provider == nil || ctx.Err() != nil {
		return Reply{}, ErrUnavailable
	}
	profile, err := h.profiles.FindByID(ctx, cmd.UserID)
	if err != nil || profile == nil {
		return Reply{}, ErrUnavailable
	}
	turn.Level = resolveLearningLevel(profile.LearningLevel)
	if h.learnerCtx != nil {
		extra, _ := h.learnerCtx.GetTutorLearnerContext(ctx, cmd.UserID)
		turn.Learner = buildLearnerContext(profile, turn.Level, extra)
	}
	if !h.budget.allow(cmd.UserID) {
		return Reply{}, ErrBudget
	}
	if h.starterCache != nil && len(turn.History) == 0 && turn.Summary == "" {
		cacheKey := starterCacheKey(cmd.UserID, turn)
		return h.starterCache.do(ctx, cacheKey, func(callCtx context.Context) (Reply, error) {
			reply, callErr := h.provider.Reply(callCtx, turn)
			if callErr != nil {
				return Reply{}, ErrUnavailable
			}
			return reply, nil
		})
	}
	reply, err := h.provider.Reply(ctx, turn)
	if err != nil {
		return Reply{}, ErrUnavailable
	}
	return reply, nil
}

func starterCacheKey(userID string, turn Turn) string {
	base := "starter|" + turn.Level + "|" + normalizeCacheText(turn.Topic) + "|" + normalizeCacheText(turn.Message)
	if turn.Learner == nil {
		return base
	}
	return base + "|u:" + userID + "|" + turn.Learner.FirstName + "|" +
		strconv.Itoa(turn.Learner.LessonsDone) + "|" +
		strconv.Itoa(turn.Learner.WordsLearned) + "|" +
		strconv.Itoa(len(turn.Learner.DifficultWords))
}

func normalizeTopic(raw string) string {
	return strings.TrimSpace(raw)
}

func resolveLearningLevel(raw string) string {
	if rank, ok := entities.LevelRank(raw); ok {
		switch {
		case rank >= 5:
			return levelAdvanced
		case rank >= 3:
			return levelIntermediate
		default:
			return levelBeginner
		}
	}
	return levelBeginner
}

func validateTurn(cmd SendTurnCommand) (Turn, error) {
	turn := Turn{
		Topic:   normalizeTopic(cmd.Topic),
		Message: strings.TrimSpace(cmd.Message),
		Summary: strings.TrimSpace(cmd.Summary),
	}
	if cmd.UserID == "" || turn.Message == "" || utf8.RuneCountInString(turn.Message) > MaxMessageRunes ||
		utf8.RuneCountInString(turn.Topic) > MaxTopicRunes ||
		utf8.RuneCountInString(turn.Summary) > MaxSummaryRunes ||
		len(cmd.History) > MaxHistory {
		return Turn{}, ErrInvalidTurn
	}
	for _, message := range cmd.History {
		message.Text = strings.TrimSpace(message.Text)
		if (message.Role != LearnerRole && message.Role != AssistantRole) ||
			message.Text == "" || utf8.RuneCountInString(message.Text) > MaxMessageRunes {
			return Turn{}, ErrInvalidTurn
		}
		turn.History = append(turn.History, message)
	}
	return turn, nil
}
