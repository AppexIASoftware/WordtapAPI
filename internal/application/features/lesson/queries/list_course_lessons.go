package queries

import (
	"context"
	"errors"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/apperrors"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

var (
	ErrCourseLessonsNotFound     = apperrors.New("No se encontró el curso.")
	ErrCourseLessonsAccessDenied = apperrors.New("No tienes permisos para ver las lecciones de este curso.")
)

type ListCourseLessonsQuery struct {
	CourseID      string
	RequesterID   string
	RequesterRole entities.UserRole
}

type ListCourseLessonsHandler struct {
	lessonRepo repositories.LessonRepository
	courseRepo repositories.CourseRepository
	policy     *access.ContentPolicy
}

func (h *ListCourseLessonsHandler) WithContentPolicy(policy *access.ContentPolicy) *ListCourseLessonsHandler {
	h.policy = policy
	return h
}

func NewListCourseLessonsHandler(lessonRepo repositories.LessonRepository, courseRepo repositories.CourseRepository) *ListCourseLessonsHandler {
	return &ListCourseLessonsHandler{lessonRepo: lessonRepo, courseRepo: courseRepo}
}

func (h *ListCourseLessonsHandler) Handle(ctx context.Context, query ListCourseLessonsQuery) ([]entities.Lesson, error) {
	if query.CourseID == "" {
		return nil, errors.New("course id is required")
	}

	if h.courseRepo != nil {
		course, err := h.courseRepo.FindByID(ctx, query.CourseID)
		if err != nil || course == nil {
			return nil, ErrCourseLessonsNotFound
		}
		isOwner := query.RequesterID != "" && course.CreatedBy != nil && *course.CreatedBy == query.RequesterID
		isAdmin := query.RequesterRole == entities.RoleAdmin
		isModerator := query.RequesterRole == entities.RoleModerator &&
			(course.Status == entities.ContentStatusInReview || access.EffectiveOwnerType(course) == entities.OwnerTypePlatform)

		if course.Status != entities.ContentStatusPublished && !isOwner && !isAdmin && !isModerator {
			if h.policy != nil {
				if err := h.policy.Authorize(ctx, course, nil, query.RequesterID, query.RequesterRole); err != nil {
					if errors.Is(err, access.ErrContentDenied) {
						return nil, ErrCourseLessonsAccessDenied
					}
					return nil, err
				}
			} else {
				return nil, ErrCourseLessonsAccessDenied
			}
		}

		lessons := course.Lessons
		// Privileged viewers (owner/admin/reviewing moderator) see the pending
		// draft clone lessons of a published course instead of the live ones.
		if course.Status == entities.ContentStatusPublished && (isOwner || isAdmin || isModerator) {
			if cloneRepo, ok := h.courseRepo.(repositories.CourseDraftCloneRepository); ok {
				if draft, derr := cloneRepo.FindPendingDraft(ctx, course.ID); derr == nil && draft != nil {
					lessons = draft.Lessons
				}
			}
		}
		if len(lessons) == 0 && h.lessonRepo != nil {
			var err error
			lessons, err = h.lessonRepo.FindByCourseID(ctx, query.CourseID)
			if err != nil {
				return nil, err
			}
		}

		if !isOwner && !isAdmin && !isModerator {
			var publishedLessons []entities.Lesson
			for _, l := range lessons {
				if l.Status == entities.ContentStatusPublished {
					l.Items = nil
					publishedLessons = append(publishedLessons, l)
				}
			}
			return publishedLessons, nil
		}

		return lessons, nil
	}

	return nil, ErrCourseLessonsAccessDenied
}
