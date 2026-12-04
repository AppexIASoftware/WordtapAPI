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
	StudentIDs   []string
	Terms        []ReinforceTermInput
	Title        string
	Message      string
	ActionURL    string
	Personalized bool
}

// ReinforceStudentTermsResult summarizes scheduled terms and delivered notifications.
type ReinforceStudentTermsResult struct {
	StudentsAffected int `json:"students_affected"`
	StudentsSkipped  int `json:"students_skipped,omitempty"`
	TermsScheduled   int `json:"terms_scheduled"`
	DevicesNotified  int `json:"devices_notified"`
}

// ReinforceStore persists immediate SM-2 review scheduling for one or more students.
type ReinforceStore interface {
	ScheduleTermsForStudents(ctx context.Context, studentIDs []string, terms []ReinforceTermInput, nowUTC time.Time) (int, error)
}

// PersonalizedReinforceStore restricts reinforcement to terms each student already practiced and still needs.
type PersonalizedReinforceStore interface {
	ScheduleExistingTermsPerStudent(ctx context.Context, studentIDs []string, terms []ReinforceTermInput, nowUTC time.Time) (map[string][]ReinforceTermInput, error)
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
	studentsSkipped := 0
	var perStudentTerms map[string][]ReinforceTermInput

	if cmd.Personalized {
		if pStore, ok := h.store.(PersonalizedReinforceStore); ok {
			var err error
			perStudentTerms, err = pStore.ScheduleExistingTermsPerStudent(ctx, studentIDs, validTerms, now)
			if err != nil {
				return nil, fmt.Errorf("failed to schedule personalized reinforcement terms: %w", err)
			}
			matchedIDs := make([]string, 0, len(studentIDs))
			for _, sid := range studentIDs {
				if termsForStudent := perStudentTerms[sid]; len(termsForStudent) > 0 {
					matchedIDs = append(matchedIDs, sid)
					scheduledCount += len(termsForStudent)
				}
			}
			studentsSkipped = len(studentIDs) - len(matchedIDs)
			studentIDs = matchedIDs
			if len(studentIDs) == 0 {
				return &ReinforceStudentTermsResult{
					StudentsAffected: 0,
					StudentsSkipped:  studentsSkipped,
					TermsScheduled:   0,
					DevicesNotified:  0,
				}, nil
			}
		}
	}

	if perStudentTerms == nil && h.store != nil {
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
	customBody := strings.TrimSpace(cmd.Message)
	baseActionURL := strings.TrimSpace(cmd.ActionURL)
	if !strings.HasPrefix(baseActionURL, "/") {
		baseActionURL = "/daily-review"
	}

	termsForUser := func(uid string) []ReinforceTermInput {
		if perStudentTerms != nil {
			return perStudentTerms[uid]
		}
		return validTerms
	}
	bodyForCount := func(n int) string {
		if customBody != "" {
			return customBody
		}
		return fmt.Sprintf("Se programaron %d término(s) clave en tu repaso diario.", n)
	}

	if h.inboxRepo != nil {
		notifications := make([]entities.Notification, len(studentIDs))
		for i, uid := range studentIDs {
			uTerms := termsForUser(uid)
			uActionURL := appendReinforcedItemIDs(baseActionURL, uTerms)
			notifications[i] = entities.Notification{
				ID:               uuid.NewString(),
				UserID:           uid,
				NotificationType: entities.NotificationTypeReminder,
				Title:            title,
				Body:             bodyForCount(len(uTerms)),
				ActionURL:        &uActionURL,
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
		if perStudentTerms != nil {
			for _, uid := range studentIDs {
				uTerms := termsForUser(uid)
				devicesNotified += h.dispatchPushBatch(ctx, []string{uid}, title, bodyForCount(len(uTerms)), appendReinforcedItemIDs(baseActionURL, uTerms))
			}
		} else {
			devicesNotified = h.dispatchPushBatch(ctx, studentIDs, title, bodyForCount(len(validTerms)), appendReinforcedItemIDs(baseActionURL, validTerms))
		}
	}

	return &ReinforceStudentTermsResult{
		StudentsAffected: len(studentIDs),
		StudentsSkipped:  studentsSkipped,
		TermsScheduled:   scheduledCount,
		DevicesNotified:  devicesNotified,
	}, nil
}

func (h *ReinforceStudentTermsHandler) dispatchPushBatch(
	ctx context.Context,
	userIDs []string,
	title, body, actionURL string,
) int {
	tokens := collectUniqueDeviceTokens(ctx, h.deviceRepo, userIDs)
	if len(tokens) == 0 {
		return 0
	}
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
	return runPushJobPool(ctx, h.pushSender, jobs, data)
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
