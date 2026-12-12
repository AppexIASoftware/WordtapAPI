package queries

import (
	"context"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

// withPendingDraft overlays a published teacher course with its pending draft
// clone (metadata + lessons) so owners/reviewers keep editing and reviewing
// the unpublished changes, while the course identity and published status are
// preserved. Returns the course unchanged when no clone exists or the
// repository lacks clone support.
func withPendingDraft(ctx context.Context, repo repositories.CourseRepository, course entities.Course) entities.Course {
	if course.Status != entities.ContentStatusPublished || course.OriginCourseID != nil {
		return course
	}
	if access.EffectiveOwnerType(&course) != entities.OwnerTypeTeacher {
		return course
	}
	cloneRepo, ok := repo.(repositories.CourseDraftCloneRepository)
	if !ok {
		return course
	}
	draft, err := cloneRepo.FindPendingDraft(ctx, course.ID)
	if err != nil || draft == nil {
		return course
	}
	view := course
	view.Title = draft.Title
	view.Description = draft.Description
	view.Level = draft.Level
	view.CategoryID = draft.CategoryID
	if draft.Category != nil {
		view.Category = draft.Category
	}
	view.CoverImageURL = draft.CoverImageURL
	view.AccessTier = draft.AccessTier
	view.PriceCents = draft.PriceCents
	view.Currency = draft.Currency
	view.SortOrder = draft.SortOrder
	view.Lessons = draft.Lessons
	view.HasPendingDraft = true
	return view
}

func withPendingDrafts(ctx context.Context, repo repositories.CourseRepository, courses []entities.Course) []entities.Course {
	for i := range courses {
		courses[i] = withPendingDraft(ctx, repo, courses[i])
	}
	return courses
}
