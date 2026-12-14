package commands_test

import (
	"context"
	"testing"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

type reviewCourseRepo struct {
	course  *entities.Course
	request *entities.CourseReviewRequest
}

func (r *reviewCourseRepo) CreateSubmission(_ context.Context, req *entities.CourseReviewRequest) error {
	r.request = req
	r.course.Status = entities.ContentStatusInReview
	return nil
}
func (r *reviewCourseRepo) UpdatePublishedAndSubmit(_ context.Context, course *entities.Course, req *entities.CourseReviewRequest) error {
	*r.course = *course
	r.request = req
	return nil
}
func (r *reviewCourseRepo) ListPending(context.Context) ([]entities.CourseReviewRequest, error) {
	return nil, nil
}
func (r *reviewCourseRepo) Decide(_ context.Context, id, admin string, status entities.CourseReviewStatus, notes *string) (*entities.CourseReviewRequest, error) {
	if r.request == nil || r.request.ID != id || r.request.Status != entities.CourseReviewStatusPending {
		return nil, context.Canceled
	}
	now := time.Now()
	r.request.Status = status
	r.request.ReviewerAdminID = &admin
	r.request.FeedbackNotes = notes
	r.request.ReviewedAt = &now
	return r.request, nil
}
func (r *reviewCourseRepo) Withdraw(_ context.Context, id, instructorID string) (*entities.CourseReviewRequest, error) {
	if r.request == nil || (r.request.ID != id && r.request.CourseID != id) || r.request.InstructorID != instructorID {
		return nil, context.Canceled
	}
	now := time.Now()
	r.request.Status = entities.CourseReviewStatusWithdrawn
	r.request.ReviewedAt = &now
	if r.course != nil {
		r.course.Status = entities.ContentStatusDraft
	}
	return r.request, nil
}
func (r *reviewCourseRepo) ListByInstructor(context.Context, string) ([]entities.CourseReviewRequest, error) {
	return nil, nil
}

type submissionCourseRepo struct{ course *entities.Course }

func (r *submissionCourseRepo) FindByID(context.Context, string) (*entities.Course, error) {
	return r.course, nil
}
func (r *submissionCourseRepo) Create(context.Context, *entities.Course) error { return nil }
func (r *submissionCourseRepo) FindByAuthor(context.Context, string) ([]entities.Course, error) {
	return nil, nil
}
func (r *submissionCourseRepo) FindPublished(context.Context) ([]entities.Course, error) {
	return nil, nil
}
func (r *submissionCourseRepo) FindAll(context.Context) ([]entities.Course, error) {
	return nil, nil
}
func (r *submissionCourseRepo) FindAllByStatus(_ context.Context, status entities.ContentStatus, ownerType entities.OwnerType) ([]entities.Course, error) {
	var result []entities.Course
	all, _ := r.FindAll(context.Background())
	for _, c := range all {
		if c.Status == status && (ownerType == "" || c.OwnerType == ownerType) {
			result = append(result, c)
		}
	}
	return result, nil
}
func (r *submissionCourseRepo) Update(context.Context, *entities.Course) error { return nil }
func (r *submissionCourseRepo) Delete(context.Context, string) error           { return nil }

func (r *submissionCourseRepo) NextSortOrder(_ context.Context, _ entities.OwnerType, _ entities.AccessTier, _ string) (int, error) {
	return 10, nil
}
func (r *submissionCourseRepo) UpdateSortOrders(_ context.Context, _ []repositories.CourseSortOrderUpdate) error {
	return nil
}

func TestSubmitCourseReviewPersistsPendingRequest(t *testing.T) {
	author := "teacher-1"
	changeSummary := "Added 10 key phrases and corrected lesson 1 pronunciation"
	course := &entities.Course{ID: "course-1", CreatedBy: &author, Status: entities.ContentStatusDraft, Lessons: []entities.Lesson{{
		ID: "lesson-1", Title: "Saludos", LinkedGamesCount: 1,
		Items: []entities.LessonItem{{ID: "item-1"}},
	}}}
	reviews := &reviewCourseRepo{course: course}
	handler := commands.NewSubmitCourseReviewHandler(&submissionCourseRepo{course}, reviews)
	result, err := handler.Handle(context.Background(), commands.SubmitCourseReviewCommand{
		CourseID:      course.ID,
		RequesterID:   author,
		RequesterRole: entities.RoleInstructor,
		ChangeSummary: &changeSummary,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != entities.ContentStatusInReview || reviews.request == nil || reviews.request.Status != entities.CourseReviewStatusPending {
		t.Fatalf("submission was not persisted: course=%+v request=%+v", result, reviews.request)
	}
	if reviews.request.ChangeSummary == nil || *reviews.request.ChangeSummary != changeSummary {
		t.Fatalf("expected change summary to be persisted, got %v", reviews.request.ChangeSummary)
	}
}

func TestSubmitPublishedCourseForReReview(t *testing.T) {
	author := "teacher-1"
	course := &entities.Course{ID: "course-pub-1", CreatedBy: &author, Status: entities.ContentStatusPublished}
	reviews := &reviewCourseRepo{course: course}
	handler := commands.NewSubmitCourseReviewHandler(&submissionCourseRepo{course}, reviews)
	result, err := handler.Handle(context.Background(), commands.SubmitCourseReviewCommand{
		CourseID:      course.ID,
		RequesterID:   author,
		RequesterRole: entities.RoleInstructor,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != entities.ContentStatusInReview || reviews.request == nil || reviews.request.Status != entities.CourseReviewStatusPending {
		t.Fatalf("published course was not re-submitted for review: course=%+v request=%+v", result, reviews.request)
	}
}

func TestReviewCourseRequiresPendingRequestAndPersistsDecision(t *testing.T) {
	mod := "mod-1"
	req := &entities.CourseReviewRequest{ID: "review-1", CourseID: "course-1", InstructorID: "teacher-1", Status: entities.CourseReviewStatusPending}
	repo := &reviewCourseRepo{request: req}
	handler := commands.NewReviewCourseHandler(repo)
	result, err := handler.Handle(context.Background(), commands.ReviewCourseCommand{
		ReviewID:     req.ID,
		ReviewerID:   mod,
		ReviewerRole: entities.RoleModerator,
		Status:       entities.CourseReviewStatusApproved,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ReviewerAdminID == nil || *result.ReviewerAdminID != mod || result.Status != entities.CourseReviewStatusApproved || result.ReviewedAt == nil {
		t.Fatalf("review metadata missing: %+v", result)
	}
}

func TestUpdatePublishedCourseTriggersReviewRequest(t *testing.T) {
	author := "teacher-1"
	newTitle := "Updated Title for Published Course"
	course := &entities.Course{ID: "course-pub-2", Title: "Old Title", CreatedBy: &author, Status: entities.ContentStatusPublished, AccessTier: entities.AccessTierCourse, PriceCents: 2000}
	reviews := &reviewCourseRepo{course: course}
	handler := commands.NewUpdateCourseHandler(&submissionCourseRepo{course}, reviews)
	result, err := handler.Handle(context.Background(), commands.UpdateCourseCommand{
		CourseID:      course.ID,
		Title:         &newTitle,
		RequesterID:   author,
		RequesterRole: entities.RoleInstructor,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != entities.ContentStatusInReview {
		t.Fatalf("expected course status in_review, got %s", result.Status)
	}
	if reviews.request == nil || reviews.request.Status != entities.CourseReviewStatusPending {
		t.Fatalf("expected review request to be created, got %+v", reviews.request)
	}
	if reviews.request.ChangeSummary == nil || *reviews.request.ChangeSummary == "" {
		t.Fatalf("expected change summary with modified field")
	}
}
