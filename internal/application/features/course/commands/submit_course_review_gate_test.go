package commands_test

import (
	"context"
	"strings"
	"testing"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

func draftCourseWithLessons(lessons []entities.Lesson) *entities.Course {
	author := "teacher-1"
	return &entities.Course{
		ID:        "course-gate-1",
		CreatedBy: &author,
		Status:    entities.ContentStatusDraft,
		Lessons:   lessons,
	}
}

func lessonWith(title string, items int, games int) entities.Lesson {
	lesson := entities.Lesson{ID: "lesson-" + title, Title: title, LinkedGamesCount: games}
	for i := 0; i < items; i++ {
		lesson.Items = append(lesson.Items, entities.LessonItem{ID: "item-" + title})
	}
	return lesson
}

func submitDraft(t *testing.T, course *entities.Course) (*recordingReviewRepo, error) {
	t.Helper()
	reviews := &recordingReviewRepo{}
	handler := commands.NewSubmitCourseReviewHandler(&submissionCourseRepo{course}, reviews)
	_, err := handler.Handle(context.Background(), commands.SubmitCourseReviewCommand{
		CourseID:      course.ID,
		RequesterID:   "teacher-1",
		RequesterRole: entities.RoleInstructor,
	})
	return reviews, err
}

func TestSubmitCourseReviewGateRejectsIncompleteContent(t *testing.T) {
	tests := []struct {
		name    string
		course  *entities.Course
		wantSub []string
	}{
		{
			name:    "course without lessons",
			course:  draftCourseWithLessons(nil),
			wantSub: []string{"no tiene lecciones"},
		},
		{
			name:    "lesson without minigame",
			course:  draftCourseWithLessons([]entities.Lesson{lessonWith("Saludos", 2, 0)}),
			wantSub: []string{"'Saludos' sin un minijuego"},
		},
		{
			name:    "lesson without cards",
			course:  draftCourseWithLessons([]entities.Lesson{lessonWith("Saludos", 0, 1)}),
			wantSub: []string{"'Saludos' sin tarjetas"},
		},
		{
			name: "second lesson incomplete is reported by name",
			course: draftCourseWithLessons([]entities.Lesson{
				lessonWith("Saludos", 2, 1),
				lessonWith("Despedidas", 0, 0),
			}),
			wantSub: []string{"'Despedidas' sin tarjetas ni un minijuego"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reviews, err := submitDraft(t, tc.course)
			if err == nil {
				t.Fatalf("expected content gate rejection, got nil error")
			}
			for _, want := range tc.wantSub {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("expected error containing %q, got %q", want, err.Error())
				}
			}
			if reviews.request != nil {
				t.Fatalf("no review request must be persisted when the gate rejects")
			}
		})
	}
}

func TestSubmitCourseReviewGateAcceptsCompleteCourse(t *testing.T) {
	course := draftCourseWithLessons([]entities.Lesson{
		lessonWith("Saludos", 2, 1),
		lessonWith("Despedidas", 3, 2),
	})
	reviews, err := submitDraft(t, course)
	if err != nil {
		t.Fatalf("complete course must pass the gate: %v", err)
	}
	if reviews.request == nil {
		t.Fatalf("expected review request to be persisted")
	}
}

func TestSubmitDraftCloneGateRejectsIncompleteDraft(t *testing.T) {
	author := "teacher-1"
	published := &entities.Course{
		ID:        "course-pub-gate",
		CreatedBy: &author,
		Status:    entities.ContentStatusPublished,
		Lessons:   []entities.Lesson{lessonWith("Saludos", 2, 1)},
	}
	draft := draftCourseWithLessons([]entities.Lesson{lessonWith("Saludos", 2, 0)})
	originID := published.ID
	draft.ID = "course-draft-gate"
	draft.OriginCourseID = &originID

	reviews := &recordingReviewRepo{}
	repo := &draftCloneCourseRepo{submissionCourseRepo: &submissionCourseRepo{published}, draft: draft}
	handler := commands.NewSubmitCourseReviewHandler(repo, reviews)
	_, err := handler.Handle(context.Background(), commands.SubmitCourseReviewCommand{
		CourseID:      published.ID,
		RequesterID:   author,
		RequesterRole: entities.RoleInstructor,
	})
	if err == nil || !strings.Contains(err.Error(), "'Saludos' sin un minijuego") {
		t.Fatalf("expected clone gate rejection naming the lesson, got %v", err)
	}
	if reviews.request != nil {
		t.Fatalf("no review request must be persisted when the clone gate rejects")
	}
}
