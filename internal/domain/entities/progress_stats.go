package entities

import (
	"math"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// UserLessonProgress registra el porcentaje y avance del usuario en cada lección.
type UserLessonProgress struct {
	ID              string     `gorm:"type:varchar(36);primaryKey" json:"id"`
	UserID          string     `gorm:"type:varchar(36);not null;uniqueIndex:idx_user_lesson,priority:1;index:idx_prog_user,priority:1" json:"user_id"`
	LessonID        string     `gorm:"type:varchar(36);not null;uniqueIndex:idx_user_lesson,priority:2" json:"lesson_id"`
	CompletedItems  int        `gorm:"default:0;not null" json:"completed_items"`
	TotalItems      int        `gorm:"default:0;not null" json:"total_items"`
	ProgressPercent float64    `gorm:"type:decimal(5,2);default:0.00;not null" json:"progress_percent"`
	StartedAt       *time.Time `json:"started_at"`
	CompletedAt     *time.Time `json:"completed_at"`
	LastPosition    int        `gorm:"default:0;not null" json:"last_position"`
	UpdatedAt       time.Time  `gorm:"index:idx_prog_user,priority:2" json:"updated_at"`

	User   *User   `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
	Lesson *Lesson `gorm:"foreignKey:LessonID;constraint:OnDelete:CASCADE" json:"lesson,omitempty"`
}

func (p *UserLessonProgress) BeforeCreate(tx *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	p.CalculateProgress()
	return nil
}

func (p *UserLessonProgress) BeforeUpdate(tx *gorm.DB) error {
	p.CalculateProgress()
	return nil
}

func (p *UserLessonProgress) CalculateProgress() {
	if p.TotalItems > 0 {
		percent := (float64(p.CompletedItems) / float64(p.TotalItems)) * 100.0
		if percent > 100.0 {
			percent = 100.0
		}
		p.ProgressPercent = percent
	} else {
		p.ProgressPercent = 0.0
	}

	if p.ProgressPercent >= 100.0 && p.CompletedAt == nil {
		now := time.Now().UTC()
		p.CompletedAt = &now
	}
}

// UserVocabulary rastrea palabras favoritas, difíciles, conteo de aciertos y parámetros SM-2 del usuario.
type UserVocabulary struct {
	ID                string     `gorm:"type:varchar(36);primaryKey" json:"id"`
	UserID            string     `gorm:"type:varchar(36);not null;index:idx_user_vocab_due,priority:1" json:"user_id"`
	ContentBankItemID *string    `gorm:"type:varchar(36);index" json:"content_bank_item_id"`
	IsFavorite        bool       `gorm:"default:false;not null" json:"is_favorite"`
	IsDifficult       bool       `gorm:"default:false;not null" json:"is_difficult"`
	TimesSeen         int        `gorm:"default:0;not null" json:"times_seen"`
	TimesCorrect      int        `gorm:"default:0;not null" json:"times_correct"`
	EaseFactor        float64    `gorm:"type:decimal(3,2);default:2.50;not null" json:"ease_factor"`
	IntervalDays      int        `gorm:"default:1;not null" json:"interval_days"`
	RepetitionNumber  int        `gorm:"default:0;not null" json:"repetition_number"`
	NextReviewDate    *time.Time `gorm:"index;index:idx_user_vocab_due,priority:2" json:"next_review_date"`
	LastReviewedAt    *time.Time `json:"last_reviewed_at"`

	User            *User            `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
	ContentBankItem *ContentBankItem `gorm:"foreignKey:ContentBankItemID;constraint:OnDelete:SET NULL" json:"content_bank_item,omitempty"`
}

func (uv *UserVocabulary) BeforeCreate(tx *gorm.DB) error {
	if uv.ID == "" {
		uv.ID = uuid.NewString()
	}
	if uv.EaseFactor <= 0 {
		uv.EaseFactor = 2.50
	}
	if uv.IntervalDays <= 0 {
		uv.IntervalDays = 1
	}
	return nil
}

// ApplySM2 actualiza los parámetros de repetición espaciada según la calidad de respuesta q (0 a 5).
func (uv *UserVocabulary) ApplySM2(q int) {
	uv.ApplySM2WithPolicy(q, DefaultSM2Policy())
}

// ApplySM2WithPolicy actualiza los parámetros de repetición espaciada aplicando la política configurada.
func (uv *UserVocabulary) ApplySM2WithPolicy(q int, policy SM2Policy) {
	policy = policy.Normalized()
	if q < 0 {
		q = 0
	} else if q > 5 {
		q = 5
	}

	if uv.EaseFactor < policy.MinEaseFactor {
		uv.EaseFactor = policy.InitialEaseFactor
	}

	if q >= 3 {
		switch uv.RepetitionNumber {
		case 0:
			uv.IntervalDays = policy.FirstIntervalDays
		case 1:
			uv.IntervalDays = policy.SecondIntervalDays
		default:
			uv.IntervalDays = int(math.Round(float64(uv.IntervalDays) * uv.EaseFactor))
		}
		uv.RepetitionNumber++
		uv.TimesCorrect++
		if q >= 4 {
			uv.IsDifficult = false
		}
	} else {
		uv.RepetitionNumber = 0
		uv.IntervalDays = policy.FirstIntervalDays
		uv.IsDifficult = true
	}

	diff := float64(5 - q)
	newEF := uv.EaseFactor + (0.1 - diff*(0.08+diff*0.02))
	if newEF < policy.MinEaseFactor {
		newEF = policy.MinEaseFactor
	}
	uv.EaseFactor = math.Round(newEF*100) / 100

	uv.TimesSeen++
	now := time.Now().UTC()
	uv.LastReviewedAt = &now
	nextReview := now.Add(time.Duration(uv.IntervalDays) * 24 * time.Hour)
	uv.NextReviewDate = &nextReview
}

// UserLearningStats almacena estadísticas acumuladas (palabras, racha, precisión y estrellas).
type UserLearningStats struct {
	UserID            string     `gorm:"type:varchar(36);primaryKey" json:"user_id"`
	WordsLearned      int        `gorm:"default:0;not null" json:"words_learned"`
	LessonsCompleted  int        `gorm:"default:0;not null" json:"lessons_completed"`
	GamesCompleted    int        `gorm:"default:0;not null" json:"games_completed"`
	TotalStars        int        `gorm:"default:0;not null" json:"total_stars"`
	TotalPoints       int        `gorm:"default:0;not null" json:"total_points"`
	CurrentStreakDays int        `gorm:"default:0;not null" json:"current_streak_days"`
	LongestStreakDays int        `gorm:"default:0;not null" json:"longest_streak_days"`
	LivesRemaining    int        `gorm:"default:5;not null" json:"lives_remaining"`
	MaxLives          int        `gorm:"default:5;not null" json:"max_lives"`
	LastLifeLostAt    *time.Time `json:"last_life_lost_at,omitempty"`
	AccuracyPercent   float64    `gorm:"type:decimal(5,2);default:0.00;not null" json:"accuracy_percent"`
	LastActivityDate  *time.Time `gorm:"type:date;index:idx_learning_last_activity" json:"last_activity_date"`
	UpdatedAt         time.Time  `json:"updated_at"`

	User *User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (s *UserLearningStats) DeductLife() bool {
	if s.LivesRemaining > 0 {
		s.LivesRemaining--
		now := time.Now().UTC()
		s.LastLifeLostAt = &now
		return true
	}
	return false
}

// NeedsExhaustionReset reports whether an exhausted balance has waited a
// full day since the last lost life (or was exhausted without a timestamp).
func (s *UserLearningStats) NeedsExhaustionReset(now time.Time) bool {
	if s.LivesRemaining > 0 {
		return false
	}
	if s.LastLifeLostAt == nil {
		return true
	}
	return !now.Before(s.LastLifeLostAt.Add(24 * time.Hour))
}

// ApplyExhaustionReset refills an exhausted balance to maxLives.
func (s *UserLearningStats) ApplyExhaustionReset(maxLives int) {
	if maxLives <= 0 {
		maxLives = 5
	}
	s.MaxLives = maxLives
	s.LivesRemaining = maxLives
	s.LastLifeLostAt = nil
}

// NextLivesResetAt returns when lives become available again, or the zero
// time when the balance is not exhausted.
func (s *UserLearningStats) NextLivesResetAt() time.Time {
	if s.LivesRemaining > 0 || s.LastLifeLostAt == nil {
		return time.Time{}
	}
	return s.LastLifeLostAt.Add(24 * time.Hour)
}

func (s *UserLearningStats) RecordVictory(starsEarned int, wordsPracticed int, now time.Time) {
	clampedStars := starsEarned
	if clampedStars < 0 {
		clampedStars = 0
	} else if clampedStars > 3 {
		clampedStars = 3
	}
	points := clampedStars * 10
	if points == 0 {
		points = 5
	}
	s.RecordVictoryWithPoints(starsEarned, wordsPracticed, now, points, true)
}

// RecordVictoryWithPoints registers a victory with an explicit points award.
// countGame already completed games only when true (distinct games, not replays).
func (s *UserLearningStats) RecordVictoryWithPoints(starsEarned int, wordsPracticed int, now time.Time, points int, countGame bool) {
	if starsEarned < 0 {
		starsEarned = 0
	} else if starsEarned > 3 {
		starsEarned = 3
	}
	s.TotalStars += starsEarned
	s.TotalPoints += points
	if s.TotalPoints < 0 {
		s.TotalPoints = 0
	}
	if countGame {
		s.GamesCompleted++
	}
	if wordsPracticed > 0 {
		s.WordsLearned += wordsPracticed
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if s.LastActivityDate == nil {
		s.CurrentStreakDays = 1
		if s.LongestStreakDays < 1 {
			s.LongestStreakDays = 1
		}
	} else {
		lastDate := time.Date(s.LastActivityDate.Year(), s.LastActivityDate.Month(), s.LastActivityDate.Day(), 0, 0, 0, 0, time.UTC)
		diffDays := int(today.Sub(lastDate).Hours() / 24)
		if diffDays == 1 {
			s.CurrentStreakDays++
			if s.CurrentStreakDays > s.LongestStreakDays {
				s.LongestStreakDays = s.CurrentStreakDays
			}
		} else if diffDays > 1 {
			s.CurrentStreakDays = 1
		}
	}
	s.LastActivityDate = &now
	s.UpdatedAt = now
}

// UserDailyActivity guarda el registro de estudio y preguntas respondidas por día.
type UserDailyActivity struct {
	ID                string    `gorm:"type:varchar(36);primaryKey" json:"id"`
	UserID            string    `gorm:"type:varchar(36);not null;uniqueIndex:idx_user_activity,priority:1;index:idx_daily_activity_date,priority:2" json:"user_id"`
	ActivityDate      time.Time `gorm:"type:date;not null;uniqueIndex:idx_user_activity,priority:2;index:idx_daily_activity_date,priority:1" json:"activity_date"`
	MinutesStudied    int       `gorm:"default:0;not null" json:"minutes_studied"`
	QuestionsAnswered int       `gorm:"default:0;not null" json:"questions_answered"`
	CorrectAnswers    int       `gorm:"default:0;not null" json:"correct_answers"`
	PointsEarned      int       `gorm:"default:0;not null" json:"points_earned"`

	User *User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (a *UserDailyActivity) BeforeCreate(tx *gorm.DB) error {
	if a.ID == "" {
		a.ID = uuid.NewString()
	}
	return nil
}
