package entities

import "time"

// TrialGuard records a pseudonymized identity that already used a free trial.
// It prevents recreating an account (after deletion) to claim another trial.
// Only HMAC hashes of the email and external provider account are stored, never raw values.
type TrialGuard struct {
	ID           uint      `gorm:"primaryKey" json:"-"`
	EmailHash    string    `gorm:"type:varchar(64);not null;uniqueIndex" json:"email_hash"`
	ProviderHash *string   `gorm:"type:varchar(64);uniqueIndex" json:"provider_hash,omitempty"`
	FirstUserID  string    `gorm:"type:varchar(36);index" json:"first_user_id"`
	CreatedAt    time.Time `gorm:"not null;index" json:"created_at"`
}
