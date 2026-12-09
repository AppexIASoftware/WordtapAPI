package legal

import (
	"context"
	"errors"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

var (
	ErrInvalidLegalDocument   = errors.New("invalid legal document")
	ErrLegalVersionNotCurrent = errors.New("legal version is not current")
	ErrLegalUnavailable       = errors.New("legal store unavailable")
)

// Acceptance sources recorded on each user acceptance.
const (
	AcceptanceSourceSignup  = "signup"
	AcceptanceSourceLogin   = "login"
	AcceptanceSourceProfile = "profile"
	AcceptanceSourceForced  = "forced"
)

// IsValidAcceptanceSource reports whether source is a supported acceptance origin.
func IsValidAcceptanceSource(source string) bool {
	switch source {
	case AcceptanceSourceSignup, AcceptanceSourceLogin, AcceptanceSourceProfile, AcceptanceSourceForced:
		return true
	default:
		return false
	}
}

// CurrentDocument is the public summary of the vigente version of a legal document.
type CurrentDocument struct {
	Slug         string    `json:"slug"`
	Version      int       `json:"version"`
	Title        string    `json:"title"`
	PublishedAt  time.Time `json:"published_at"`
	BodyMarkdown string    `json:"body_markdown,omitempty"`
}

// Store persists legal documents and user acceptances.
type Store interface {
	Publish(ctx context.Context, doc entities.LegalDocument) (entities.LegalDocument, error)
	CurrentDocuments(ctx context.Context, includeBody bool) ([]CurrentDocument, error)
	RecordAcceptance(ctx context.Context, acc entities.LegalAcceptance) error
	ListAcceptances(ctx context.Context, userID string) ([]entities.LegalAcceptance, error)
}
