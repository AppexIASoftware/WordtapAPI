package notificationdispatch

import (
	"context"
	"testing"
	"time"
)

type stubAutoClassroomStore struct {
	candidates []AutoReinforceClassroomCandidate
	marked     []string
}

func (s *stubAutoClassroomStore) ListDueAutoReinforceClassrooms(_ context.Context, _ time.Time, _ int) ([]AutoReinforceClassroomCandidate, error) {
	return s.candidates, nil
}

func (s *stubAutoClassroomStore) MarkClassroomAutoReinforced(_ context.Context, classroomID string, _ time.Time) error {
	s.marked = append(s.marked, classroomID)
	return nil
}

func TestClassroomAutoReinforceWorker(t *testing.T) {
	store := &stubReinforceStore{}
	inboxRepo := &stubInboxForWorker{}
	handler := NewReinforceStudentTermsHandler(store, inboxRepo, nil, nil)

	clsStore := &stubAutoClassroomStore{
		candidates: []AutoReinforceClassroomCandidate{
			{
				ClassroomID: "cls-empty",
				Name:        "Sin tropiezos",
				StudentIDs:  []string{"stu-1"},
				Terms:       []ReinforceTermInput{},
			},
			{
				ClassroomID: "cls-due",
				Name:        "Ingles A1",
				GameKey:     "scramble",
				StudentIDs:  []string{"stu-1", "stu-2"},
				Terms: []ReinforceTermInput{
					{ItemID: "cb-1", ItemKind: "content_bank", Term: "backpack"},
					{ItemID: "cb-2", ItemKind: "content_bank", Term: "eraser"},
				},
			},
		},
	}

	worker := NewClassroomAutoReinforceWorker(clsStore, handler)
	processed, err := worker.RunOnce(context.Background(), time.Now().UTC())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if processed != 1 {
		t.Fatalf("expected 1 classroom processed, got %d", processed)
	}
	if len(clsStore.marked) != 1 || clsStore.marked[0] != "cls-due" {
		t.Fatalf("expected only cls-due marked, got %v", clsStore.marked)
	}
	if len(inboxRepo.items) != 2 || inboxRepo.items[0].ActionURL == nil || *inboxRepo.items[0].ActionURL != "/daily-review?archetype=scramble&items=cb-1,cb-2" {
		t.Fatalf("unexpected inbox action URLs: %+v", inboxRepo.items)
	}
}
