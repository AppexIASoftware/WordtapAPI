package commands

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// cardPayload mirrors the JSON the Studio builder stores in content_text.
type cardPayload struct {
	En string `json:"en"`
	Es string `json:"es"`
}

func truncateRunes(text string, max int) string {
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	return strings.TrimSpace(string(runes[:max])) + "…"
}

// readableCardText converts a raw/JSON content_text into a human label:
// `en (es)` when the builder JSON is present, plain text otherwise.
func readableCardText(raw string) string {
	text := strings.TrimSpace(raw)
	var payload cardPayload
	if err := json.Unmarshal([]byte(text), &payload); err == nil && strings.TrimSpace(payload.En) != "" {
		label := strings.TrimSpace(payload.En)
		if es := strings.TrimSpace(payload.Es); es != "" && es != label {
			label += " (" + es + ")"
		}
		return truncateRunes(label, 140)
	}
	return truncateRunes(text, 140)
}

func itemDiffLabel(item entities.LessonItem) string {
	if item.ContentText != nil && strings.TrimSpace(*item.ContentText) != "" {
		return readableCardText(*item.ContentText)
	}
	if item.ContentBankItem != nil {
		target := strings.TrimSpace(item.ContentBankItem.TargetText)
		prompt := strings.TrimSpace(item.ContentBankItem.PromptText)
		if target != "" {
			if prompt != "" && prompt != target {
				return truncateRunes(target+" ("+prompt+")", 140)
			}
			return truncateRunes(target, 140)
		}
		if prompt != "" {
			return truncateRunes(prompt, 140)
		}
	}
	if item.ContentBankItemID != nil && *item.ContentBankItemID != "" {
		return "tarjeta " + *item.ContentBankItemID
	}
	return "tarjeta sin texto"
}

func strPtrValue(ptr *string) string {
	if ptr == nil {
		return ""
	}
	return *ptr
}

func sameStringPtr(a, b *string) bool {
	return strPtrValue(a) == strPtrValue(b)
}

// buildDraftDiff compares a published course against its draft clone and
// returns human-readable change entries for the review request diff summary.
func buildDraftDiff(published *entities.Course, draft *entities.Course) []string {
	var changes []string

	if draft.Title != published.Title {
		changes = append(changes, fmt.Sprintf("Título: '%s' -> '%s'", published.Title, draft.Title))
	}
	if !sameStringPtr(published.Description, draft.Description) {
		changes = append(changes, "Descripción actualizada")
	}
	if draft.Level != published.Level {
		changes = append(changes, fmt.Sprintf("Nivel: '%s' -> '%s'", published.Level, draft.Level))
	}
	if !sameStringPtr(published.CoverImageURL, draft.CoverImageURL) {
		changes = append(changes, "Portada actualizada")
	}
	if !sameStringPtr(published.CategoryID, draft.CategoryID) {
		changes = append(changes, "Categoría temática actualizada")
	}
	if draft.AccessTier != published.AccessTier {
		changes = append(changes, fmt.Sprintf("Tier: '%s' -> '%s'", published.AccessTier, draft.AccessTier))
	}
	if draft.PriceCents != published.PriceCents {
		changes = append(changes, fmt.Sprintf("Precio: S/ %.2f -> S/ %.2f", float64(published.PriceCents)/100.0, float64(draft.PriceCents)/100.0))
	}

	publishedByID := make(map[string]entities.Lesson, len(published.Lessons))
	for _, lesson := range published.Lessons {
		publishedByID[lesson.ID] = lesson
	}
	matchedOrigins := make(map[string]bool)

	for _, draftLesson := range draft.Lessons {
		if draftLesson.OriginLessonID == nil || *draftLesson.OriginLessonID == "" {
			changes = append(changes, fmt.Sprintf("Lección nueva: '%s' (+%d tarjetas)", draftLesson.Title, len(draftLesson.Items)))
			continue
		}
		originID := *draftLesson.OriginLessonID
		matchedOrigins[originID] = true
		original, ok := publishedByID[originID]
		if !ok {
			changes = append(changes, fmt.Sprintf("Lección nueva: '%s'", draftLesson.Title))
			continue
		}
		if draftLesson.Title != original.Title {
			changes = append(changes, fmt.Sprintf("Lección '%s': título '%s' -> '%s'", original.Title, original.Title, draftLesson.Title))
		}
		if !sameStringPtr(original.Description, draftLesson.Description) {
			changes = append(changes, fmt.Sprintf("Lección '%s': descripción actualizada", original.Title))
		}
		if draftLesson.SortOrder != original.SortOrder {
			changes = append(changes, fmt.Sprintf("Lección '%s': orden %d -> %d", original.Title, original.SortOrder, draftLesson.SortOrder))
		}

		draftItemsByOrigin := make(map[string]entities.LessonItem, len(draftLesson.Items))
		for _, draftItem := range draftLesson.Items {
			if draftItem.OriginItemID == nil || *draftItem.OriginItemID == "" {
				changes = append(changes, fmt.Sprintf("Lección '%s': + tarjeta '%s'", original.Title, itemDiffLabel(draftItem)))
				continue
			}
			draftItemsByOrigin[*draftItem.OriginItemID] = draftItem
		}
		for _, originalItem := range original.Items {
			draftItem, ok := draftItemsByOrigin[originalItem.ID]
			if !ok {
				changes = append(changes, fmt.Sprintf("Lección '%s': - tarjeta '%s'", original.Title, itemDiffLabel(originalItem)))
				continue
			}
			changed := false
			if !sameStringPtr(originalItem.ContentText, draftItem.ContentText) {
				changed = true
			}
			if strPtrValue(originalItem.ContentBankItemID) != strPtrValue(draftItem.ContentBankItemID) {
				changed = true
			}
			if originalItem.ItemType != draftItem.ItemType || originalItem.IsRequired != draftItem.IsRequired {
				changed = true
			}
			if changed {
				changes = append(changes, fmt.Sprintf("Lección '%s': tarjeta editada '%s'", original.Title, itemDiffLabel(draftItem)))
			} else if originalItem.SortOrder != draftItem.SortOrder {
				changes = append(changes, fmt.Sprintf("Lección '%s': tarjeta reordenada '%s'", original.Title, itemDiffLabel(draftItem)))
			}
		}
	}

	for _, lesson := range published.Lessons {
		if !matchedOrigins[lesson.ID] {
			changes = append(changes, fmt.Sprintf("Lección eliminada: '%s'", lesson.Title))
		}
	}

	return changes
}

// buildSnapshotDiff compares a draft course against its baseline snapshot
// (the content as of the last submission/withdrawal). Lessons and items match
// by ID or by origin link in either direction, so both snapshot clones and
// draft-clone lineages resolve.
func buildSnapshotDiff(baseline *entities.Course, current *entities.Course) []string {
	var changes []string

	baselineLessonByID := make(map[string]entities.Lesson, len(baseline.Lessons))
	baselineLessonByOriginID := make(map[string]entities.Lesson, len(baseline.Lessons))
	for _, lesson := range baseline.Lessons {
		baselineLessonByID[lesson.ID] = lesson
		if lesson.OriginLessonID != nil && *lesson.OriginLessonID != "" {
			baselineLessonByOriginID[*lesson.OriginLessonID] = lesson
		}
	}

	matchedBaselineLessons := make(map[string]bool)
	for _, currentLesson := range current.Lessons {
		baseLesson, ok := baselineLessonByOriginID[currentLesson.ID]
		if !ok && currentLesson.OriginLessonID != nil {
			baseLesson, ok = baselineLessonByID[*currentLesson.OriginLessonID]
		}
		if !ok {
			changes = append(changes, fmt.Sprintf("Lección nueva: '%s' (+%d tarjetas)", currentLesson.Title, len(currentLesson.Items)))
			continue
		}
		matchedBaselineLessons[baseLesson.ID] = true

		if currentLesson.Title != baseLesson.Title {
			changes = append(changes, fmt.Sprintf("Lección '%s': título '%s' -> '%s'", baseLesson.Title, baseLesson.Title, currentLesson.Title))
		}
		if !sameStringPtr(baseLesson.Description, currentLesson.Description) {
			changes = append(changes, fmt.Sprintf("Lección '%s': descripción actualizada", baseLesson.Title))
		}
		if currentLesson.SortOrder != baseLesson.SortOrder {
			changes = append(changes, fmt.Sprintf("Lección '%s': orden %d -> %d", baseLesson.Title, baseLesson.SortOrder, currentLesson.SortOrder))
		}

		baselineItemByID := make(map[string]entities.LessonItem, len(baseLesson.Items))
		baselineItemByOriginID := make(map[string]entities.LessonItem, len(baseLesson.Items))
		for _, item := range baseLesson.Items {
			baselineItemByID[item.ID] = item
			if item.OriginItemID != nil && *item.OriginItemID != "" {
				baselineItemByOriginID[*item.OriginItemID] = item
			}
		}

		matchedBaselineItems := make(map[string]bool)
		for _, currentItem := range currentLesson.Items {
			baseItem, ok := baselineItemByOriginID[currentItem.ID]
			if !ok && currentItem.OriginItemID != nil {
				baseItem, ok = baselineItemByID[*currentItem.OriginItemID]
			}
			if !ok {
				changes = append(changes, fmt.Sprintf("Lección '%s': + tarjeta '%s'", currentLesson.Title, itemDiffLabel(currentItem)))
				continue
			}
			matchedBaselineItems[baseItem.ID] = true
			changed := !sameStringPtr(baseItem.ContentText, currentItem.ContentText) ||
				strPtrValue(baseItem.ContentBankItemID) != strPtrValue(currentItem.ContentBankItemID) ||
				baseItem.ItemType != currentItem.ItemType || baseItem.IsRequired != currentItem.IsRequired
			if changed {
				changes = append(changes, fmt.Sprintf("Lección '%s': tarjeta editada '%s'", currentLesson.Title, itemDiffLabel(currentItem)))
			} else if baseItem.SortOrder != currentItem.SortOrder {
				changes = append(changes, fmt.Sprintf("Lección '%s': tarjeta reordenada '%s'", currentLesson.Title, itemDiffLabel(currentItem)))
			}
		}
		for _, baseItem := range baseLesson.Items {
			if !matchedBaselineItems[baseItem.ID] {
				changes = append(changes, fmt.Sprintf("Lección '%s': - tarjeta '%s'", baseLesson.Title, itemDiffLabel(baseItem)))
			}
		}
	}

	for _, lesson := range baseline.Lessons {
		if !matchedBaselineLessons[lesson.ID] {
			changes = append(changes, fmt.Sprintf("Lección eliminada: '%s'", lesson.Title))
		}
	}

	return changes
}

// buildDraftInventory lists the current content of a draft course submitted
// for review. Draft courses have no published baseline to diff against (they
// were never published, or returned to draft after a legacy withdrawal), so
// the reviewer inspects the submitted content itself: one entry per card.
func buildDraftInventory(course *entities.Course) []string {
	const maxEntries = 200
	var entries []string
	total := 0
	for _, lesson := range course.Lessons {
		if len(lesson.Items) == 0 {
			entries = append(entries, fmt.Sprintf("Lección '%s': sin tarjetas", lesson.Title))
			total++
			continue
		}
		for _, item := range lesson.Items {
			entries = append(entries, fmt.Sprintf("Lección '%s': tarjeta '%s'", lesson.Title, itemDiffLabel(item)))
			total++
		}
	}
	if len(entries) == 0 {
		return []string{"Sin contenido en el curso"}
	}
	if total > maxEntries {
		entries = entries[:maxEntries]
		entries = append(entries, fmt.Sprintf("… y %d tarjetas más en el curso", total-maxEntries))
	}
	return entries
}
