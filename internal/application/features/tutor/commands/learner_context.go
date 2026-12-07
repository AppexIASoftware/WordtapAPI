package commands

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

const (
	maxFirstNameRunes    = 24
	maxLessonTitleRunes  = 48
	maxVocabTermRunes    = 32
	maxRecentLessons     = 4
	maxDifficultWords    = 5
)

// LearnerContext summarizes non-sensitive learner profile and progress for personalized tutoring.
type LearnerContext struct {
	FirstName       string   `json:"first_name,omitempty"`
	LevelRaw        string   `json:"level_label,omitempty"`
	PreferredLang   string   `json:"preferred_lang,omitempty"`
	StreakDays      int      `json:"streak_days,omitempty"`
	LessonsDone     int      `json:"lessons_completed,omitempty"`
	WordsLearned    int      `json:"words_learned,omitempty"`
	AccuracyPercent int      `json:"accuracy_percent,omitempty"`
	ActiveCourse    string   `json:"active_course,omitempty"`
	RecentLessons   []string `json:"recent_lessons,omitempty"`
	DifficultWords  []string `json:"difficult_words,omitempty"`
}

func buildLearnerContext(profile *entities.User, resolvedLevel string, extra *LearnerContext) *LearnerContext {
	if profile == nil && extra == nil {
		return nil
	}
	out := &LearnerContext{}
	if profile != nil {
		out.FirstName = extractFirstName(profile.Name)
		rawLevel := sanitizeContextText(strings.ToLower(profile.LearningLevel), 24)
		if rawLevel != "" && rawLevel != resolvedLevel {
			out.LevelRaw = rawLevel
		}
		if profile.PreferredLanguage == LangEnglish || profile.PreferredLanguage == LangSpanish {
			out.PreferredLang = profile.PreferredLanguage
		}
		if stats := profile.LearningStats; stats != nil {
			out.StreakDays = max(0, stats.CurrentStreakDays)
			out.LessonsDone = max(0, stats.LessonsCompleted)
			out.WordsLearned = max(0, stats.WordsLearned)
			acc := int(math.Round(stats.AccuracyPercent))
			if acc > 100 {
				acc = 100
			} else if acc < 0 {
				acc = 0
			}
			out.AccuracyPercent = acc
		}
	}
	if extra != nil {
		out.ActiveCourse = sanitizeContextText(extra.ActiveCourse, maxLessonTitleRunes)
		out.RecentLessons = sanitizeList(extra.RecentLessons, maxRecentLessons, maxLessonTitleRunes)
		out.DifficultWords = sanitizeList(extra.DifficultWords, maxDifficultWords, maxVocabTermRunes)
	}
	if out.FirstName == "" && out.LevelRaw == "" && out.PreferredLang == "" &&
		out.StreakDays == 0 && out.LessonsDone == 0 && out.WordsLearned == 0 &&
		out.AccuracyPercent == 0 && out.ActiveCourse == "" &&
		len(out.RecentLessons) == 0 && len(out.DifficultWords) == 0 {
		return nil
	}
	return out
}

func extractFirstName(fullName string) string {
	cleaned := sanitizeContextText(fullName, maxFirstNameRunes*2)
	if cleaned == "" {
		return ""
	}
	first := strings.Fields(cleaned)[0]
	return TruncateRunes(first, maxFirstNameRunes)
}

func sanitizeList(items []string, maxItems, maxRunes int) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, maxItems)
	out := make([]string, 0, min(len(items), maxItems))
	for _, raw := range items {
		cleaned := sanitizeContextText(raw, maxRunes)
		if cleaned == "" {
			continue
		}
		key := strings.ToLower(cleaned)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, cleaned)
		if len(out) >= maxItems {
			break
		}
	}
	return out
}

func sanitizeContextText(raw string, maxRunes int) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, raw)
	clean = strings.Join(strings.Fields(clean), " ")
	return TruncateRunes(clean, maxRunes)
}

// TruncateRunes caps raw to at most limit UTF-8 runes without splitting multi-byte characters.
func TruncateRunes(raw string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(raw) <= limit {
		return raw
	}
	count := 0
	for i := range raw {
		if count == limit {
			return raw[:i]
		}
		count++
	}
	return raw
}
