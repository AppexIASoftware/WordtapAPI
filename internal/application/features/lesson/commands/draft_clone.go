package commands

import (
	"context"
	"fmt"

	courseAccess "github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/apperrors"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

// draftCloneEligible reports whether content edits to this course must go to a
// draft clone instead of the published original.
func draftCloneEligible(course *entities.Course, requesterID string, role entities.UserRole) bool {
	return course != nil &&
		course.Status == entities.ContentStatusPublished &&
		role == entities.RoleInstructor &&
		courseAccess.EffectiveOwnerType(course) == entities.OwnerTypeTeacher &&
		course.CreatedBy != nil && *course.CreatedBy == requesterID
}

// ensureDraftClone returns the pending draft clone of a published course,
// creating it on first content edit. Non-eligible courses (or repositories
// without the clone capability) return themselves.
func ensureDraftClone(
	ctx context.Context,
	courseRepo repositories.CourseRepository,
	course *entities.Course,
	requesterID string,
	role entities.UserRole,
) (*entities.Course, error) {
	if !draftCloneEligible(course, requesterID, role) {
		return course, nil
	}
	cloneRepo, ok := courseRepo.(repositories.CourseDraftCloneRepository)
	if !ok {
		return course, nil
	}
	draft, err := cloneRepo.FindPendingDraft(ctx, course.ID)
	if err != nil {
		return nil, err
	}
	if draft != nil {
		return draft, nil
	}
	return cloneRepo.ClonePublishedCourse(ctx, course)
}

// resolveDraftLesson maps a published lesson ID to its draft-clone counterpart
// (creating the clone on first edit). A clone already submitted for review
// (in_review) blocks further edits. The returned course is the effective
// (published or draft clone) course that owns the resolved lesson.
func resolveDraftLesson(
	ctx context.Context,
	courseRepo repositories.CourseRepository,
	lessonRepo repositories.LessonRepository,
	course *entities.Course,
	lessonID string,
	requesterID string,
	role entities.UserRole,
) (string, *entities.Course, error) {
	effectiveCourse, err := ensureDraftClone(ctx, courseRepo, course, requesterID, role)
	if err != nil {
		return "", nil, err
	}
	if effectiveCourse.Status == entities.ContentStatusInReview {
		return "", nil, apperrors.New("Los cambios ya están en revisión: no puedes seguir editando hasta que el administrador decida.")
	}
	if effectiveCourse.ID == course.ID || lessonID == "" {
		return lessonID, effectiveCourse, nil
	}

	lesson, err := lessonRepo.FindByID(ctx, lessonID)
	if err != nil {
		return "", nil, err
	}
	if lesson != nil && lesson.CourseID == effectiveCourse.ID {
		return lessonID, effectiveCourse, nil
	}
	originRepo, ok := lessonRepo.(repositories.LessonDraftCloneRepository)
	if !ok {
		return "", nil, fmt.Errorf("draft lesson mapping unavailable")
	}
	cloneLesson, err := originRepo.FindByOriginID(ctx, lessonID, effectiveCourse.ID)
	if err != nil {
		return "", nil, err
	}
	if cloneLesson == nil {
		return "", nil, fmt.Errorf("draft lesson mapping not found")
	}
	return cloneLesson.ID, effectiveCourse, nil
}

// resolveOriginItemID preserves the published origin link when saving an item
// that lives in a draft clone: editing a published card keeps pointing at the
// published original; editing a card already inside the clone keeps its link.
func resolveOriginItemID(
	ctx context.Context,
	lessonRepo repositories.LessonRepository,
	lesson *entities.Lesson,
	lessonID string,
	itemID string,
	resolvedItemID string,
) *string {
	if itemID == "" {
		return nil
	}
	if originRepo, ok := lessonRepo.(repositories.LessonDraftCloneRepository); ok {
		if cloneItem, err := originRepo.FindItemByOriginID(ctx, itemID, lessonID); err == nil && cloneItem != nil {
			if cloneItem.OriginItemID != nil {
				return cloneItem.OriginItemID
			}
			publishedID := itemID
			return &publishedID
		}
	}
	if lesson != nil {
		for _, existingItem := range lesson.Items {
			if existingItem.ID == resolvedItemID {
				return existingItem.OriginItemID
			}
		}
	}
	return nil
}

// resolveDraftItem maps a published item ID to its draft-clone counterpart
// within the resolved lesson when present.
func resolveDraftItem(
	ctx context.Context,
	lessonRepo repositories.LessonRepository,
	lessonID string,
	itemID string,
) (string, error) {
	if itemID == "" {
		return itemID, nil
	}
	originRepo, ok := lessonRepo.(repositories.LessonDraftCloneRepository)
	if !ok {
		return itemID, nil
	}
	cloneItem, err := originRepo.FindItemByOriginID(ctx, itemID, lessonID)
	if err != nil {
		return "", err
	}
	if cloneItem != nil {
		return cloneItem.ID, nil
	}
	return itemID, nil
}
