package entities

import "time"

// TutorDailyUsage persists per-student daily Tutor AI consumption (turns, tokens, TTS, improvements) in MySQL.
type TutorDailyUsage struct {
	UserID           string    `gorm:"type:varchar(36);primaryKey" json:"user_id"`
	UsageDate        string    `gorm:"type:varchar(10);primaryKey;index:idx_tutor_usage_date" json:"usage_date"`
	TurnsUsed        int       `gorm:"default:0;not null" json:"turns_used"`
	TokensUsed       int       `gorm:"default:0;not null" json:"tokens_used"`
	SpeechUsed       int       `gorm:"default:0;not null" json:"speech_used"`
	ImprovementsUsed int       `gorm:"default:0;not null" json:"improvements_used"`
	UpdatedAt        time.Time `gorm:"not null" json:"updated_at"`
}
