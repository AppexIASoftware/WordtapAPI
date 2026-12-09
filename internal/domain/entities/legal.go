package entities

import "time"

// Legal document slugs published by Wordtap (public pages live under /legal/<slug> in WordtapStudio).
const (
	LegalSlugPrivacy  = "privacidad"
	LegalSlugTerms    = "terminos"
	LegalSlugSecurity = "seguridad"
)

// IsValidLegalSlug reports whether slug is one of the supported legal documents.
func IsValidLegalSlug(slug string) bool {
	return slug == LegalSlugPrivacy || slug == LegalSlugTerms || slug == LegalSlugSecurity
}

// LegalDocument is one published version of a legal text. Exactly one version per slug is current.
type LegalDocument struct {
	ID           uint      `gorm:"primaryKey" json:"-"`
	Slug         string    `gorm:"type:varchar(40);not null;uniqueIndex:idx_legal_slug_version,priority:1" json:"slug"`
	Version      int       `gorm:"not null;uniqueIndex:idx_legal_slug_version,priority:2" json:"version"`
	Title        string    `gorm:"type:varchar(160);not null" json:"title"`
	BodyMarkdown string    `gorm:"type:longtext;not null" json:"body_markdown"`
	IsCurrent    bool      `gorm:"not null;default:false;index:idx_legal_current" json:"is_current"`
	PublishedAt  time.Time `gorm:"not null" json:"published_at"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// LegalAcceptance records that a user accepted a specific version of a legal document.
type LegalAcceptance struct {
	ID         uint      `gorm:"primaryKey" json:"-"`
	UserID     string    `gorm:"type:varchar(36);not null;uniqueIndex:idx_legal_acceptance_user,priority:1" json:"user_id"`
	Slug       string    `gorm:"type:varchar(40);not null;uniqueIndex:idx_legal_acceptance_user,priority:2" json:"slug"`
	Version    int       `gorm:"not null;uniqueIndex:idx_legal_acceptance_user,priority:3" json:"version"`
	Source     string    `gorm:"type:varchar(20);not null" json:"source"`
	AcceptedAt time.Time `gorm:"not null" json:"accepted_at"`
}
