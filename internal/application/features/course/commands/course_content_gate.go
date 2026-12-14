package commands

import (
	"fmt"
	"strings"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/apperrors"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// validateCourseContentForReview ensures a course can be completed end to end
// in the student app before it goes to review: every lesson needs at least one
// card and one active linked minigame (a lesson without a game cannot be
// completed, so the sequential path dead-ends there). Item/game counts come
// from the transient WordsCount/LinkedGamesCount populated by FindByID and
// FindPendingDraft; preloaded Items are accepted as fallback.
func validateCourseContentForReview(course *entities.Course) error {
	if len(course.Lessons) == 0 {
		return apperrors.New("El curso no tiene lecciones. Agregá al menos una lección con tarjetas y un minijuego.")
	}

	problems := make([]string, 0)
	for _, lesson := range course.Lessons {
		missing := make([]string, 0, 2)
		if len(lesson.Items) == 0 && lesson.WordsCount == 0 {
			missing = append(missing, "tarjetas")
		}
		if lesson.LinkedGamesCount == 0 {
			missing = append(missing, "un minijuego")
		}
		if len(missing) > 0 {
			title := strings.TrimSpace(lesson.Title)
			if title == "" {
				title = "Lección sin título"
			}
			problems = append(problems, fmt.Sprintf("'%s' sin %s", title, strings.Join(missing, " ni ")))
		}
	}
	if len(problems) > 0 {
		return apperrors.New("Completá el contenido antes de enviar a revisión: " + strings.Join(problems, "; ") + ".")
	}
	return nil
}
