package queries

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

// GetLessonDetailQuery represents the query parameter for retrieving lesson details.
type GetLessonDetailQuery struct {
	Identifier    string
	RequesterID   string
	RequesterRole entities.UserRole
}

// LessonItemDTO represents a study item or card within a lesson for the mobile client.
type LessonItemDTO struct {
	ID                 string `json:"id"`
	BadgeType          string `json:"badgeType"`
	BadgeValue         string `json:"badgeValue"`
	Title              string `json:"title"`
	Translation        string `json:"translation"`
	ExampleOrPronounce string `json:"exampleOrPronounce"`
	Note               string `json:"note"`
	NoteType           string `json:"noteType"`
}

// lessonCardPayload mirrors the inline card JSON stored in LessonItem.ContentText by Studio.
type lessonCardPayload struct {
	EN          string `json:"en"`
	ES          string `json:"es"`
	Title       string `json:"title"`
	Term        string `json:"term"`
	Translation string `json:"translation"`
	IPA         string `json:"ipa"`
	Example     string `json:"example"`
	Note        string `json:"note"`
	NoteType    string `json:"noteType"`
	BadgeType   string `json:"badgeType"`
}

// LessonDetailDTO is the structured response consumed by the mobile application.
type LessonDetailDTO struct {
	ID           string          `json:"id"`
	Title        string          `json:"title"`
	Subtitle     string          `json:"subtitle"`
	Intro        string          `json:"intro"`
	SectionTitle string          `json:"sectionTitle"`
	AccessTier   string          `json:"accessTier"`
	CategoryName string          `json:"categoryName"`
	Items        []LessonItemDTO `json:"items"`
}

// GetLessonDetailHandler processes the lesson detail query (CQRS query handler).
type GetLessonDetailHandler struct {
	repo   repositories.LessonRepository
	policy *access.ContentPolicy
}

func (h *GetLessonDetailHandler) WithContentPolicy(policy *access.ContentPolicy) *GetLessonDetailHandler {
	h.policy = policy
	return h
}

// NewGetLessonDetailHandler initializes the query handler.
func NewGetLessonDetailHandler(repo repositories.LessonRepository) *GetLessonDetailHandler {
	return &GetLessonDetailHandler{repo: repo}
}

// Handle executes the lookup and transforms the entity into a decoupled DTO for the mobile app.
func (h *GetLessonDetailHandler) Handle(ctx context.Context, query GetLessonDetailQuery) (*LessonDetailDTO, error) {
	lesson, err := h.repo.FindByIDOrSlug(ctx, query.Identifier)
	if err != nil {
		return nil, err
	}
	if lesson == nil {
		return nil, access.ErrContentDenied
	}
	if err := h.policy.Authorize(ctx, lesson.Course, lesson, query.RequesterID, query.RequesterRole); err != nil {
		return nil, err
	}

	introText := ""
	subtitleText := "Domina los conceptos esenciales"
	if lesson.Description != nil && strings.TrimSpace(*lesson.Description) != "" {
		introText = strings.TrimSpace(*lesson.Description)
		subtitleText = strings.TrimSpace(*lesson.Description)
	}

	dto := &LessonDetailDTO{
		ID:           lesson.ID,
		Title:        lesson.Title,
		Subtitle:     subtitleText,
		AccessTier:   string(lesson.AccessTier),
		SectionTitle: "Tarjetas de estudio",
		Intro:        introText,
		Items:        make([]LessonItemDTO, 0, len(lesson.Items)),
	}

	if lesson.Description != nil {
		dto.Subtitle = *lesson.Description
	}

	if lesson.Category != nil {
		dto.CategoryName = lesson.Category.Name
	}

	seenCards := make(map[string]int)
	for _, item := range lesson.Items {
		itemDTO := LessonItemDTO{
			ID:        item.ID,
			BadgeType: "number",
			NoteType:  "bulb",
		}

		var payload lessonCardPayload
		inlineNote := ""
		if item.ContentText != nil && strings.TrimSpace(*item.ContentText) != "" {
			if err := json.Unmarshal([]byte(*item.ContentText), &payload); err == nil {
				inlineNote = strings.TrimSpace(payload.Note)
			} else {
				// Plain-text content is a pedagogical note next to the vault word.
				inlineNote = strings.TrimSpace(*item.ContentText)
			}
		}

		// Vault-referenced words resolve from the content bank first (same
		// precedence as game content), so teacher courses built from the
		// vault never render blank study cards in the app.
		if vault := item.ContentBankItem; vault != nil {
			if title := strings.TrimSpace(vault.TargetText); title != "" {
				itemDTO.Title = title
			}
			if translation := strings.TrimSpace(vault.PromptText); translation != "" {
				itemDTO.Translation = translation
			}
			if vault.IPA != nil {
				itemDTO.ExampleOrPronounce = strings.TrimSpace(*vault.IPA)
			}
			if inlineNote == "" && vault.Explanation != nil {
				inlineNote = strings.TrimSpace(*vault.Explanation)
			}
		}

		if itemDTO.Title == "" {
			itemDTO.Title = firstNonBlank(payload.EN, payload.Term, payload.Title)
		}
		if itemDTO.Translation == "" {
			itemDTO.Translation = firstNonBlank(payload.ES, payload.Translation)
		}
		if example := firstNonBlank(payload.Example, payload.IPA); example != "" {
			itemDTO.ExampleOrPronounce = example
		}
		itemDTO.Note = inlineNote
		if v := firstNonBlank(payload.NoteType); v != "" {
			itemDTO.NoteType = v
		}
		if v := firstNonBlank(payload.BadgeType); v != "" {
			itemDTO.BadgeType = v
		}

		if itemDTO.Title == "" && itemDTO.Translation == "" &&
			itemDTO.ExampleOrPronounce == "" && itemDTO.Note == "" {
			continue
		}

		// The same word may exist twice in a lesson (once as a vault-linked
		// item with a note, once as an inline card with an example). Merge
		// duplicates into the first card instead of repeating the word.
		if itemDTO.Title != "" {
			key := strings.ToLower(itemDTO.Title) + "|" + strings.ToLower(itemDTO.Translation)
			if idx, dup := seenCards[key]; dup {
				existing := &dto.Items[idx]
				if existing.Note == "" {
					existing.Note = itemDTO.Note
				}
				if isSentenceExample(itemDTO.ExampleOrPronounce) && !isSentenceExample(existing.ExampleOrPronounce) {
					existing.ExampleOrPronounce = itemDTO.ExampleOrPronounce
				}
				continue
			}
			seenCards[key] = len(dto.Items)
		}

		itemDTO.BadgeValue = fmt.Sprintf("%d", len(dto.Items)+1)
		dto.Items = append(dto.Items, itemDTO)
	}

	return dto, nil
}

// isSentenceExample distinguishes example sentences from IPA pronunciations
// ("/biː/"), which are less useful when merging duplicate cards.
func isSentenceExample(value string) bool {
	trimmed := strings.TrimSpace(value)
	return trimmed != "" && !strings.HasPrefix(trimmed, "/")
}

func firstNonBlank(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
