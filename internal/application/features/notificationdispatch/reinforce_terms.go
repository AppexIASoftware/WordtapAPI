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
	actionURL := "/daily-review"

	for _, uid := range studentIDs {
		if h.inboxRepo != nil {
			_ = h.inboxRepo.Create(ctx, &entities.Notification{
				ID:               uuid.NewString(),
				UserID:           uid,
				NotificationType: entities.NotificationTypeReminder,
				Title:            title,
				Body:             body,
				ActionURL:        &actionURL,
				SentAt:           &now,
				CreatedAt:        now,
			})
		}
	}

	devicesNotified := 0
	if h.pushSender != nil && h.deviceRepo != nil {
		tokens, err := h.deviceRepo.GetTokensByUsers(ctx, studentIDs)
		if err == nil && len(tokens) > 0 {
			data := map[string]string{
				"type":       string(entities.NotificationTypeReminder),
				"action_url": actionURL,
			}
			for _, token := range tokens {
				if sendErr := h.pushSender.Send(ctx, token, title, body, data); sendErr == nil {
					devicesNotified++
				}
			}
		}
	}

	return &ReinforceStudentTermsResult{
		StudentsAffected: len(studentIDs),
		TermsScheduled:   scheduledCount,
		DevicesNotified:  devicesNotified,
	}, nil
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
