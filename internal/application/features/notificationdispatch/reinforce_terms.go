package notificationdispatch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/inbox"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/push"
	"github.com/google/uuid"
)

var (
	ErrNoStudentsSelected = errors.New("se requiere al menos un estudiante para enviar refuerzo")
	ErrNoTermsSelected    = errors.New("selecciona al menos un término para reforzar")
)

// ReinforceTermInput identifies a term to prioritize in SM-2 (by ID or fallback term text).
type ReinforceTermInput struct {
	ItemID   string `json:"item_id"`
	ItemKind string `json:"item_kind"`
	Term     string `json:"term"`
}

// ReinforceStudentTermsCommand schedules selected terms for immediate SM-2 review and notifies students.
type ReinforceStudentTermsCommand struct {
	StudentIDs []string
	Terms      []ReinforceTermInput
	Title      string
	Message    string
	ActionURL  string
}

// ReinforceStudentTermsResult summarizes scheduled terms and delivered notifications.
type ReinforceStudentTermsResult struct {
	StudentsAffected int `json:"students_affected"`
	TermsScheduled   int `json:"terms_scheduled"`
	DevicesNotified  int `json:"devices_notified"`
}

// ReinforceStore persists immediate SM-2 review scheduling for one or more students.
type ReinforceStore interface {
	ScheduleTermsForStudents(ctx context.Context, studentIDs []string, terms []ReinforceTermInput, nowUTC time.Time) (int, error)
}

// ReinforceStudentTermsHandler orchestrates SM-2 term scheduling, inbox notifications, and push alerts.
type ReinforceStudentTermsHandler struct {
	store      ReinforceStore
	inboxRepo  inbox.Repository
	deviceRepo domainRepo.DeviceRepository
	pushSender push.PushSender
}

// NewReinforceStudentTermsHandler creates a ReinforceStudentTermsHandler.
func NewReinforceStudentTermsHandler(
	store ReinforceStore,
	inboxRepo inbox.Repository,
	deviceRepo domainRepo.DeviceRepository,
	pushSender push.PushSender,
) *ReinforceStudentTermsHandler {
	return &ReinforceStudentTermsHandler{
		store:      store,
		inboxRepo:  inboxRepo,
		deviceRepo: deviceRepo,
		pushSender: pushSender,
	}
}

// Handle schedules immediate SM-2 reviews and dispatches inbox + push reminders to target students.
func (h *ReinforceStudentTermsHandler) Handle(ctx context.Context, cmd ReinforceStudentTermsCommand) (*ReinforceStudentTermsResult, error) {
	studentIDs := dedupeTrimmed(cmd.StudentIDs)
	if len(studentIDs) == 0 {
		return nil, ErrNoStudentsSelected
	}

	validTerms := make([]ReinforceTermInput, 0, len(cmd.Terms))
	for _, t := range cmd.Terms {
		t.ItemID = strings.TrimSpace(t.ItemID)
		t.ItemKind = strings.TrimSpace(t.ItemKind)
		t.Term = strings.TrimSpace(t.Term)
		if t.ItemID != "" || t.Term != "" {
			validTerms = append(validTerms, t)
		}
	}
	if len(validTerms) == 0 {
		return nil, ErrNoTermsSelected
	}

	now := time.Now().UTC()
	scheduledCount := 0
	if h.store != nil {
		var err error
		scheduledCount, err = h.store.ScheduleTermsForStudents(ctx, studentIDs, validTerms, now)
		if err != nil {
			return nil, fmt.Errorf("failed to schedule reinforcement terms: %w", err)
		}
	}

	title := strings.TrimSpace(cmd.Title)
	if title == "" {
		title = "Refuerzo recomendado listo para hoy"
	}
	body := strings.TrimSpace(cmd.Message)
	if body == "" {
		body = fmt.Sprintf("Se programaron %d término(s) clave en tu repaso diario.", len(validTerms))
	}
	actionURL := strings.TrimSpace(cmd.ActionURL)
	if !strings.HasPrefix(actionURL, "/") {
		actionURL = "/daily-review"
	}
	actionURL = appendReinforcedItemIDs(actionURL, validTerms)

	if h.inboxRepo != nil {
		notifications := make([]entities.Notification, len(studentIDs))
		for i, uid := range studentIDs {
			notifications[i] = entities.Notification{
				ID:               uuid.NewString(),
				UserID:           uid,
				NotificationType: entities.NotificationTypeReminder,
				Title:            title,
				Body:             body,
				ActionURL:        &actionURL,
				SentAt:           &now,
				CreatedAt:        now,
			}
		}
		if err := h.inboxRepo.CreateBatch(ctx, notifications); err != nil {
			return nil, fmt.Errorf("failed to create reinforcement inbox items: %w", err)
		}
	}

	devicesNotified := 0
	if h.pushSender != nil && h.deviceRepo != nil {
		tokens := collectUniqueDeviceTokens(ctx, h.deviceRepo, studentIDs)
		if len(tokens) > 0 {
			data := map[string]string{
				"type":       string(entities.NotificationTypeReminder),
				"action_url": actionURL,
			}
			jobs := make([]pushDispatchJob, len(tokens))
			for i, tok := range tokens {
				jobs[i] = pushDispatchJob{
					token: tok,
					title: title,
					body:  body,
				}
			}
			devicesNotified = runPushJobPool(ctx, h.pushSender, jobs, data)
		}
	}

	return &ReinforceStudentTermsResult{
		StudentsAffected: len(studentIDs),
		TermsScheduled:   scheduledCount,
		DevicesNotified:  devicesNotified,
	}, nil
}

func collectUniqueDeviceTokens(ctx context.Context, deviceRepo domainRepo.DeviceRepository, userIDs []string) []string {
	var raw []string
	if batchRepo, ok := deviceRepo.(tokenMapProvider); ok {
		if m, err := batchRepo.GetTokensByUsersMap(ctx, userIDs); err == nil {
			for _, list := range m {
				raw = append(raw, list...)
			}
			return dedupeTrimmed(raw)
		}
	}
	if tokens, err := deviceRepo.GetTokensByUsers(ctx, userIDs); err == nil {
		raw = tokens
	}
	return dedupeTrimmed(raw)
}

func appendReinforcedItemIDs(baseURL string, terms []ReinforceTermInput) string {
	if strings.Contains(baseURL, "items=") {
		return baseURL
	}
	rawIDs := make([]string, 0, len(terms))
	for _, t := range terms {
		if t.ItemID != "" {
			rawIDs = append(rawIDs, t.ItemID)
		}
	}
	ids := dedupeTrimmed(rawIDs)
	if len(ids) == 0 {
		return baseURL
	}
	if len(ids) > 25 {
		ids = ids[:25]
	}
	sep := "?"
	if strings.Contains(baseURL, "?") {
		sep = "&"
	}
	return baseURL + sep + "items=" + strings.Join(ids, ",")
}

func dedupeTrimmed(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, raw := range values {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// NormalizeReinforceArchetype maps UI game keys to supported mobile daily-review archetypes.
func NormalizeReinforceArchetype(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "match", "word_match":
		return "match"
	case "speed", "speed_translation":
		return "speed"
	case "scramble", "word_scramble":
		return "scramble"
	case "listening", "listening_quiz":
		return "listening"
	default:
		return ""
	}
}

// BuildDailyReviewActionURL builds the /daily-review deep link with an optional archetype query.
func BuildDailyReviewActionURL(gameKey string) string {
	if archetype := NormalizeReinforceArchetype(gameKey); archetype != "" {
		return "/daily-review?archetype=" + archetype
	}
	return "/daily-review"
}
