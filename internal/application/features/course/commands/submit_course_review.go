package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/apperrors"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

type SubmitCourseReviewCommand struct {
	CourseID      string
	RequesterID   string
	RequesterRole entities.UserRole
	ChangeSummary *string
}

type SubmitCourseReviewHandler struct {
	courseRepo repositories.CourseRepository
	reviewRepo repositories.CourseReviewRepository
}

func NewSubmitCourseReviewHandler(courseRepo repositories.CourseRepository, reviewRepo repositories.CourseReviewRepository) *SubmitCourseReviewHandler {
	return &SubmitCourseReviewHandler{courseRepo: courseRepo, reviewRepo: reviewRepo}
}

func (h *SubmitCourseReviewHandler) Handle(ctx context.Context, cmd SubmitCourseReviewCommand) (*entities.Course, error) {
	if cmd.CourseID == "" {
		return nil, errors.New("course id is required")
	}

	course, err := h.courseRepo.FindByID(ctx, cmd.CourseID)
	if err != nil {
		return nil, fmt.Errorf("course not found: %w", err)
	}

	isStaffReviewer := cmd.RequesterRole == entities.RoleAdmin || cmd.RequesterRole == entities.RoleModerator
	isAuthor := cmd.RequesterRole == entities.RoleInstructor && cmd.RequesterID != "" && course.CreatedBy != nil && *course.CreatedBy == cmd.RequesterID

	if !isAuthor && !(isStaffReviewer && course.Status == entities.ContentStatusPublished) {
		return nil, apperrors.New("Solo el docente autor puede enviar el curso a revisión.")
	}

	// State transition validation: can submit draft or published course (re-review)
	if course.Status == entities.ContentStatusInReview {
		return nil, apperrors.New("El curso ya está en revisión.")
	}
	if course.Status != entities.ContentStatusDraft && course.Status != entities.ContentStatusPublished {
		return nil, fmt.Errorf("cannot submit course with status '%s' for review", course.Status)
	}

	instructorID := cmd.RequesterID
	if course.CreatedBy != nil && *course.CreatedBy != "" {
		instructorID = *course.CreatedBy
	}

	diffSummary := "{}"

	// Draft-clone path: a published teacher course with unpublished content
	// changes submits the clone; the published course stays live until the
	// reviewer decides. Changes are detected automatically against published.
	if course.Status == entities.ContentStatusPublished && isAuthor {
		if cloneRepo, ok := h.courseRepo.(repositories.CourseDraftCloneRepository); ok {
			draft, err := cloneRepo.FindPendingDraft(ctx, course.ID)
			if err != nil {
				return nil, err
			}
			if draft == nil {
				// No pending changes: record that explicitly in the diff so the
				// reviewer never sees an empty inspector for a change submission.
				markerJSON, _ := json.Marshal(map[string]any{
					"fields_changed": []string{"Sin cambios de contenido pendientes detectados"},
					"updated_at":     time.Now(),
				})
				diffSummary = string(markerJSON)
			}
			if draft != nil {
				if draft.Status == entities.ContentStatusInReview {
					return nil, apperrors.New("Los cambios ya están en revisión.")
				}
				// Gate de completitud sobre el clon: lo que se apruebe debe poder
				// completarse en la app (tarjetas + minijuego por lección).
				if err := validateCourseContentForReview(draft); err != nil {
					return nil, err
				}
				changes := buildDraftDiff(course, draft)
				now := time.Now()
				diffJSON, _ := json.Marshal(map[string]any{
					"fields_changed": changes,
					"updated_at":     now,
					"draft":          true,
				})
				summary := cmd.ChangeSummary
				if summary == nil || strings.TrimSpace(*summary) == "" {
					auto := "Actualización de contenido publicado"
					if len(changes) > 0 {
						auto = strings.Join(changes, "; ")
						if len(auto) > 900 {
							auto = auto[:900]
						}
					}
					summary = &auto
				}
				draftID := draft.ID
				request := &entities.CourseReviewRequest{
					CourseID:      course.ID,
					DraftCourseID: &draftID,
					InstructorID:  instructorID,
					Status:        entities.CourseReviewStatusPending,
					ChangeSummary: summary,
					DiffSummary:   string(diffJSON),
					SubmittedAt:   now,
				}
				if err := h.reviewRepo.CreateSubmission(ctx, request); err != nil {
					return nil, fmt.Errorf("failed to submit course changes for review: %w", err)
				}
				course.HasPendingDraft = true
				return course, nil
			}
		}
	}

	// Draft submissions diff against their baseline snapshot (content as of
	// the last submission/withdrawal) when one exists; otherwise record the
	// submitted content inventory so the reviewer always sees lessons/cards.
	if course.Status == entities.ContentStatusDraft {
		// Gate de completitud: un curso incompleto nunca llega a revisión ni se publica.
		if err := validateCourseContentForReview(course); err != nil {
			return nil, err
		}
		if cloneRepo, ok := h.courseRepo.(repositories.CourseDraftCloneRepository); ok {
			baseline, err := cloneRepo.FindContentSnapshot(ctx, course.ID)
			if err != nil {
				return nil, err
			}
			var changes []string
			if baseline != nil {
				changes = buildSnapshotDiff(baseline, course)
				if len(changes) == 0 {
					changes = []string{"Sin cambios de contenido pendientes detectados"}
				}
			} else {
				changes = buildDraftInventory(course)
			}
			inventoryJSON, _ := json.Marshal(map[string]any{
				"fields_changed": changes,
				"updated_at":     time.Now(),
			})
			diffSummary = string(inventoryJSON)
		} else {
			inventoryJSON, _ := json.Marshal(map[string]any{
				"fields_changed": buildDraftInventory(course),
				"updated_at":     time.Now(),
			})
			diffSummary = string(inventoryJSON)
		}
	}

	request := &entities.CourseReviewRequest{
		CourseID:      course.ID,
		InstructorID:  instructorID,
		Status:        entities.CourseReviewStatusPending,
		ChangeSummary: cmd.ChangeSummary,
		DiffSummary:   diffSummary,
		SubmittedAt:   time.Now(),
	}
	if err := h.reviewRepo.CreateSubmission(ctx, request); err != nil {
		return nil, fmt.Errorf("failed to submit course for review: %w", err)
	}

	// Advance the baseline to the just-submitted content (best effort: a
	// failure only means the next diff still compares against the older base).
	if course.Status == entities.ContentStatusDraft {
		if cloneRepo, ok := h.courseRepo.(repositories.CourseDraftCloneRepository); ok {
			if err := cloneRepo.ReplaceContentSnapshot(ctx, course); err != nil {
				fmt.Fprintf(os.Stderr, "[snapshot] replace failed for course %s: %v\n", course.ID, err)
			}
		}
	}

	course.Status = entities.ContentStatusInReview
	course.UpdatedAt = request.SubmittedAt
	return course, nil
}
