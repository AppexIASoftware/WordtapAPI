package notificationdispatch

import (
	"context"
	"fmt"
	"log"
	"time"
)

// AutoReinforceClassroomCandidate holds an active classroom eligible for scheduled SM-2 reinforcement.
type AutoReinforceClassroomCandidate struct {
	ClassroomID string
	Name        string
	GameKey     string
	StudentIDs  []string
	Terms       []ReinforceTermInput
}

// ClassroomAutoReinforceStore loads classrooms due for automated reinforcement and persists run timestamps.
type ClassroomAutoReinforceStore interface {
	ListDueAutoReinforceClassrooms(ctx context.Context, nowUTC time.Time, limit int) ([]AutoReinforceClassroomCandidate, error)
	MarkClassroomAutoReinforced(ctx context.Context, classroomID string, ranAt time.Time) error
}

// ClassroomAutoReinforceWorker periodically sends targeted SM-2 reinforcement to struggling students
// in classrooms where the teacher enabled automated reinforcement.
type ClassroomAutoReinforceWorker struct {
	store     ClassroomAutoReinforceStore
	handler   *ReinforceStudentTermsHandler
	batchSize int
}

// NewClassroomAutoReinforceWorker constructs a ClassroomAutoReinforceWorker.
func NewClassroomAutoReinforceWorker(
	store ClassroomAutoReinforceStore,
	handler *ReinforceStudentTermsHandler,
) *ClassroomAutoReinforceWorker {
	return &ClassroomAutoReinforceWorker{
		store:     store,
		handler:   handler,
		batchSize: 100,
	}
}

// Start runs RunOnce periodically until ctx is cancelled.
func (w *ClassroomAutoReinforceWorker) Start(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if _, err := w.RunOnce(ctx, now.UTC()); err != nil {
				log.Printf("classroom auto-reinforce worker error: %v", err)
			}
		}
	}
}

// RunOnce processes due classrooms and dispatches targeted reinforcement via ReinforceStudentTermsHandler.
func (w *ClassroomAutoReinforceWorker) RunOnce(ctx context.Context, nowUTC time.Time) (int, error) {
	if w.store == nil || w.handler == nil {
		return 0, nil
	}
	candidates, err := w.store.ListDueAutoReinforceClassrooms(ctx, nowUTC, w.batchSize)
	if err != nil || len(candidates) == 0 {
		return 0, err
	}

	processed := 0
	for _, cls := range candidates {
		if len(cls.StudentIDs) == 0 || len(cls.Terms) == 0 {
			continue
		}
		terms := cls.Terms
		if len(terms) > 6 {
			terms = terms[:6]
		}
		res, err := w.handler.Handle(ctx, ReinforceStudentTermsCommand{
			StudentIDs:   cls.StudentIDs,
			Terms:        terms,
			Title:        fmt.Sprintf("Repaso Automático — %s", cls.Name),
			Message:      fmt.Sprintf("Tu aula detectó %d término(s) críticos para reforzar hoy.", len(terms)),
			ActionURL:    BuildDailyReviewActionURL(cls.GameKey),
			Personalized: true,
		})
		if err != nil {
			continue
		}
		if res.StudentsAffected > 0 {
			_ = w.store.MarkClassroomAutoReinforced(ctx, cls.ClassroomID, nowUTC)
			processed++
		}
	}
	return processed, nil
}
