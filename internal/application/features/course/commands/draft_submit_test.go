package commands_test

import (
	"context"
	"strings"
	"testing"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

func strPtr(s string) *string { return &s }

type draftCloneCourseRepo struct {
	*submissionCourseRepo
	draft        *entities.Course
	snapshot     *entities.Course
	snapshotUsed bool
}

func (r *draftCloneCourseRepo) FindPendingDraft(context.Context, string) (*entities.Course, error) {
	return r.draft, nil
}

func (r *draftCloneCourseRepo) ClonePublishedCourse(_ context.Context, published *entities.Course) (*entities.Course, error) {
	return published, nil
}

func (r *draftCloneCourseRepo) FindContentSnapshot(context.Context, string) (*entities.Course, error) {
	return r.snapshot, nil
}

func (r *draftCloneCourseRepo) ReplaceContentSnapshot(context.Context, *entities.Course) error {
	r.snapshotUsed = true
	return nil
}

type recordingReviewRepo struct {
	request *entities.CourseReviewRequest
}

func (r *recordingReviewRepo) CreateSubmission(_ context.Context, req *entities.CourseReviewRequest) error {
	r.request = req
	return nil
}
func (r *recordingReviewRepo) ListPending(context.Context) ([]entities.CourseReviewRequest, error) {
	return nil, nil
}
func (r *recordingReviewRepo) Decide(context.Context, string, string, entities.CourseReviewStatus, *string) (*entities.CourseReviewRequest, error) {
	return nil, nil
}
func (r *recordingReviewRepo) Withdraw(context.Context, string, string) (*entities.CourseReviewRequest, error) {
	return nil, nil
}
func (r *recordingReviewRepo) ListByInstructor(context.Context, string) ([]entities.CourseReviewRequest, error) {
	return nil, nil
}

func TestSubmitDraftCourseWithSnapshotDiffsAgainstBaseline(t *testing.T) {
	author := "teacher-1"
	lessonOrigin := "lesson-cur-1"
	itemOriginKeep := "item-cur-keep"
	itemOriginGone := "item-cur-gone"
	baseline := &entities.Course{
		ID:        "course-base-1",
		CreatedBy: &author,
		Status:    entities.ContentStatusSnapshot,
		Lessons: []entities.Lesson{{
			ID:             "lesson-base-1",
			Title:          "Saludos",
			OriginLessonID: &lessonOrigin,
			Items: []entities.LessonItem{
				{ID: "item-base-keep", OriginItemID: &itemOriginKeep, ContentText: strPtr(`{"en":"hello","es":"hola"}`)},
				{ID: "item-base-gone", OriginItemID: &itemOriginGone, ContentText: strPtr(`{"en":"old card","es":"tarjeta vieja"}`)},
			},
		}},
	}
	course := &entities.Course{
		ID:        "course-draft-11",
		CreatedBy: &author,
		Status:    entities.ContentStatusDraft,
		Lessons: []entities.Lesson{{
			ID:               "lesson-cur-1",
			Title:            "Saludos",
			LinkedGamesCount: 1,
			Items: []entities.LessonItem{
				{ID: "item-cur-keep", ContentText: strPtr(`{"en":"hello","es":"hola"}`)},
				{ID: "item-cur-new", ContentText: strPtr(`{"en":"brand new","es":"nueva"}`)},
			},
		}},
	}
	reviews := &recordingReviewRepo{}
	repo := &draftCloneCourseRepo{submissionCourseRepo: &submissionCourseRepo{course}, snapshot: baseline}
	handler := commands.NewSubmitCourseReviewHandler(repo, reviews)

	_, err := handler.Handle(context.Background(), commands.SubmitCourseReviewCommand{
		CourseID:      course.ID,
		RequesterID:   author,
		RequesterRole: entities.RoleInstructor,
	})
	if err != nil {
		t.Fatal(err)
	}
	if reviews.request == nil {
		t.Fatalf("expected a review request to be persisted")
	}
	for _, want := range []string{"+ tarjeta 'brand new (nueva)'", "- tarjeta 'old card (tarjeta vieja)'"} {
		if !strings.Contains(reviews.request.DiffSummary, want) {
			t.Fatalf("expected snapshot delta %q in diff, got %s", want, reviews.request.DiffSummary)
		}
	}
	if !repo.snapshotUsed {
		t.Fatalf("expected baseline snapshot to advance after submission")
	}
}

func TestSubmitDraftCourseRecordsContentInventoryDiff(t *testing.T) {
	author := "teacher-1"
	course := &entities.Course{
		ID:        "course-draft-10",
		CreatedBy: &author,
		Status:    entities.ContentStatusDraft,
		Lessons: []entities.Lesson{{
			ID:               "lesson-draft-10",
			Title:            "Saludos",
			LinkedGamesCount: 1,
			Items: []entities.LessonItem{
				{ID: "item-10-a", ContentText: strPtr(`{"en":"hello","es":"hola"}`)},
				{ID: "item-10-b", ContentText: strPtr(`{"en":"goodbye","es":"adiós"}`)},
			},
		}},
	}
	reviews := &recordingReviewRepo{}
	handler := commands.NewSubmitCourseReviewHandler(&submissionCourseRepo{course}, reviews)

	_, err := handler.Handle(context.Background(), commands.SubmitCourseReviewCommand{
		CourseID:      course.ID,
		RequesterID:   author,
		RequesterRole: entities.RoleInstructor,
	})
	if err != nil {
		t.Fatal(err)
	}
	if reviews.request == nil {
		t.Fatalf("expected a review request to be persisted")
	}
	for _, want := range []string{"Lección 'Saludos': tarjeta 'hello (hola)'", "Lección 'Saludos': tarjeta 'goodbye (adiós)'"} {
		if !strings.Contains(reviews.request.DiffSummary, want) {
			t.Fatalf("expected inventory entry %q in diff, got %s", want, reviews.request.DiffSummary)
		}
	}
}

func TestSubmitPublishedCourseWithoutDraftRecordsNoChangesMarker(t *testing.T) {
	author := "teacher-1"
	course := &entities.Course{ID: "course-pub-10", CreatedBy: &author, Status: entities.ContentStatusPublished}
	courseRepo := &draftCloneCourseRepo{
		submissionCourseRepo: &submissionCourseRepo{course: course},
		draft:                nil,
	}
	reviews := &recordingReviewRepo{}
	handler := commands.NewSubmitCourseReviewHandler(courseRepo, reviews)

	_, err := handler.Handle(context.Background(), commands.SubmitCourseReviewCommand{
		CourseID:      course.ID,
		RequesterID:   author,
		RequesterRole: entities.RoleInstructor,
	})
	if err != nil {
		t.Fatal(err)
	}
	if reviews.request == nil || reviews.request.DraftCourseID != nil {
		t.Fatalf("expected legacy request without draft, got %+v", reviews.request)
	}
	if !strings.Contains(reviews.request.DiffSummary, "Sin cambios de contenido pendientes detectados") {
		t.Fatalf("expected explicit no-changes marker in diff, got %s", reviews.request.DiffSummary)
	}
}

func TestSubmitPublishedCourseWithDraftCloneKeepsPublishedLive(t *testing.T) {
	author := "teacher-1"
	bankID := "bank-1"
	published := &entities.Course{
		ID:        "course-pub-9",
		Title:     "Curso Publicado",
		CreatedBy: &author,
		Status:    entities.ContentStatusPublished,
		Lessons: []entities.Lesson{{
			ID:    "lesson-pub-1",
			Title: "Saludos",
			Items: []entities.LessonItem{{
				ID: "item-pub-1", ContentBankItemID: &bankID,
				ContentBankItem: &entities.ContentBankItem{TargetText: "hello"},
			}},
		}},
	}
	draftOriginLesson := "lesson-pub-1"
	draftOriginItem := "item-pub-1"
	draft := &entities.Course{
		ID:        "course-draft-9",
		Title:     "Curso Publicado",
		CreatedBy: &author,
		Status:    entities.ContentStatusDraft,
		Lessons: []entities.Lesson{{
			ID:               "lesson-draft-1",
			Title:            "Saludos",
			LinkedGamesCount: 1,
			OriginLessonID:   &draftOriginLesson,
			Items: []entities.LessonItem{
				{
					ID: "item-draft-1", ContentBankItemID: &bankID, OriginItemID: &draftOriginItem,
					ContentBankItem: &entities.ContentBankItem{TargetText: "hello"},
				},
				{
					ID:          "item-draft-2",
					ContentText: strPtr(`{"en":"cite sources accurately","es":"citar fuentes con precisión","ipa":"/saɪt/","noteType":"bulb"}`),
				},
			},
		}},
	}
	originID := published.ID
	draft.OriginCourseID = &originID

	courseRepo := &draftCloneCourseRepo{
		submissionCourseRepo: &submissionCourseRepo{course: published},
		draft:                draft,
	}
	reviews := &recordingReviewRepo{}
	handler := commands.NewSubmitCourseReviewHandler(courseRepo, reviews)

	result, err := handler.Handle(context.Background(), commands.SubmitCourseReviewCommand{
		CourseID:      published.ID,
		RequesterID:   author,
		RequesterRole: entities.RoleInstructor,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != entities.ContentStatusPublished {
		t.Fatalf("published course must stay live, got %s", result.Status)
	}
	if !result.HasPendingDraft {
		t.Fatalf("expected HasPendingDraft=true on submitted course")
	}
	if reviews.request == nil {
		t.Fatalf("expected a review request to be persisted")
	}
	if reviews.request.DraftCourseID == nil || *reviews.request.DraftCourseID != draft.ID {
		t.Fatalf("expected request bound to draft clone, got %+v", reviews.request.DraftCourseID)
	}
	if !strings.Contains(reviews.request.DiffSummary, "cite sources accurately (citar fuentes con precisión)") {
		t.Fatalf("expected auto-detected diff to show the readable card label, got %s", reviews.request.DiffSummary)
	}
	if strings.Contains(reviews.request.DiffSummary, `"en":`) {
		t.Fatalf("expected diff without raw builder JSON, got %s", reviews.request.DiffSummary)
	}
}
