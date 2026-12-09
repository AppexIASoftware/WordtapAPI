package repositories

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// trialGuardKey derives the HMAC key for identity hashes. It prefers a dedicated
// secret and falls back to JWT_SECRET; empty means guard checks are disabled.
func trialGuardKey() string {
	if key := strings.TrimSpace(os.Getenv("TRIAL_GUARD_HMAC_KEY")); key != "" {
		return key
	}
	return strings.TrimSpace(os.Getenv("JWT_SECRET"))
}

// hashTrialIdentity returns a keyed hash of an email or provider account id ("" when unkeyed/empty).
func hashTrialIdentity(value string) string {
	key := trialGuardKey()
	normalized := strings.ToLower(strings.TrimSpace(value))
	if key == "" || normalized == "" {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(normalized))
	return hex.EncodeToString(mac.Sum(nil))
}

func trialGuardHashes(tx *gorm.DB, userID string) (emailHash string, providerHash string, err error) {
	var user entities.User
	if err := tx.Select("email").Take(&user, "id = ?", userID).Error; err != nil {
		return "", "", err
	}
	emailHash = hashTrialIdentity(user.Email)

	var account entities.UserAuthAccount
	if err := tx.Select("provider_account_id").
		Where("user_id = ?", userID).
		Order("created_at ASC").
		Take(&account).Error; err == nil {
		providerHash = hashTrialIdentity(account.ProviderAccountID)
	} else if err != gorm.ErrRecordNotFound {
		return "", "", err
	}
	return emailHash, providerHash, nil
}

// recordTrialGuardTx stores the user's identity hashes once (idempotent on conflicts).
func recordTrialGuardTx(tx *gorm.DB, userID string) error {
	emailHash, providerHash, err := trialGuardHashes(tx, userID)
	if err != nil || emailHash == "" {
		return err
	}
	guard := entities.TrialGuard{
		EmailHash:   emailHash,
		FirstUserID: userID,
		CreatedAt:   time.Now().UTC(),
	}
	if providerHash != "" {
		guard.ProviderHash = &providerHash
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&guard).Error
}

// hasTrialGuardByIdentity reports whether any guard matches the user's email/provider hashes.
func (r *MySQLBillingRepository) hasTrialGuardByIdentity(ctx context.Context, userID string) (bool, error) {
	emailHash, providerHash, err := trialGuardHashes(r.db.WithContext(ctx), userID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return false, nil
		}
		return false, err
	}
	if emailHash == "" && providerHash == "" {
		return false, nil
	}
	query := r.db.WithContext(ctx).Model(&entities.TrialGuard{})
	if emailHash != "" && providerHash != "" {
		query = query.Where("email_hash = ? OR provider_hash = ?", emailHash, providerHash)
	} else if emailHash != "" {
		query = query.Where("email_hash = ?", emailHash)
	} else {
		query = query.Where("provider_hash = ?", providerHash)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}
