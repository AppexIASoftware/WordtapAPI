package notificationdispatch

import (
	"context"
	"testing"
	"time"
)

type stubReinforceStore struct{ calls int }

func (s *stubReinforceStore) ScheduleTermsForStudents(_ context.Context, studentIDs []string, terms []ReinforceTermInput, _ time.Time) (int, error) {
	s.calls++
	return len(studentIDs) * len(terms), nil
}

func TestReinforceStudentTermsHandler(t *testing.T) {
	store := &stubReinforceStore{}
	inboxRepo := &stubInboxForWorker{}
	pushSender := &stubPushForWorker{}
	h := NewReinforceStudentTermsHandler(store, inboxRepo, &stubDeviceForWorker{tokens: []string{"tok-a", "tok-b"}}, pushSender)

	if _, err := h.Handle(context.Background(), ReinforceStudentTermsCommand{}); err == nil {
		t.Fatalf("expected error on missing students")
	}

	res, err := h.Handle(context.Background(), ReinforceStudentTermsCommand{
		StudentIDs: []string{"stu-1", "stu-1", "stu-2"},
		Terms:      []ReinforceTermInput{{ItemID: "cb-1", Term: "through"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.StudentsAffected != 2 || res.TermsScheduled != 2 || res.DevicesNotified != 2 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(inboxRepo.items) != 2 || store.calls != 1 {
		t.Fatalf("expected 2 inbox entries and 1 store call, got inbox=%d store=%d", len(inboxRepo.items), store.calls)
	}
	if inboxRepo.items[0].ActionURL == nil || *inboxRepo.items[0].ActionURL != "/daily-review?items=cb-1" {
		t.Fatalf("expected /daily-review?items=cb-1 action_url, got %v", inboxRepo.items[0].ActionURL)
	}

	res2, err := h.Handle(context.Background(), ReinforceStudentTermsCommand{
		StudentIDs: []string{"stu-1"},
		Terms:      []ReinforceTermInput{{ItemID: "cb-2", Term: "know"}},
		ActionURL:  "/daily-review?archetype=scramble",
	})
	if err != nil || res2.StudentsAffected != 1 {
		t.Fatalf("unexpected error or count: res=%+v err=%v", res2, err)
	}
	if got := inboxRepo.items[2].ActionURL; got == nil || *got != "/daily-review?archetype=scramble&items=cb-2" {
		t.Fatalf("expected custom archetype + items action_url, got %v", got)
	}
}
