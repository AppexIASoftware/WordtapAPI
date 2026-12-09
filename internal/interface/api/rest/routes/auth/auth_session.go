package auth

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/user/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/security"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

func suspendedAccountMessage(role entities.UserRole, reason string) string {
	if role == entities.RoleInstructor {
		return fmt.Sprintf("Tu cuenta docente está suspendida. Motivo: %s", reason)
	}
	return fmt.Sprintf("Tu cuenta está suspendida. Motivo: %s", reason)
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// Refresh maneja POST /api/v1/auth/refresh. Rota el refresh token de forma
// atómica: revoca el presentado y persiste el nuevo en una sola transacción.
func (r *AuthRouter) Refresh(c *echo.Context) error {
	var req RefreshTokenRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	token := strings.TrimSpace(req.RefreshToken)
	if token == "" {
		return response.Fail(c, http.StatusBadRequest, "No se recibió la sesión a renovar.")
	}

	ctx := c.Request().Context()
	tokenHash := security.HashToken(token)

	session, err := r.userRepo.FindSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.Fail(c, http.StatusUnauthorized, "Tu sesión expiró. Iniciá sesión de nuevo.")
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo renovar la sesión.", err)
	}
	if session.User == nil {
		return response.Fail(c, http.StatusUnauthorized, "Tu sesión expiró. Iniciá sesión de nuevo.")
	}
	if !session.User.IsActive {
		reason := "Suspensión administrativa preventiva"
		if r.teacherAppRepo != nil {
			if app, err := r.teacherAppRepo.FindByUserID(ctx, session.UserID); err == nil && app != nil && app.RejectionReason != nil && *app.RejectionReason != "" {
				reason = *app.RejectionReason
			}
		}
		return c.JSON(http.StatusForbidden, map[string]any{
			"error":   "account_suspended",
			"message": suspendedAccountMessage(session.User.Role, reason),
			"reason":  reason,
		})
	}

	// Generar ambos tokens antes de rotar evita revocar la sesión si la emisión falla.
	accessToken, expiresIn, err := r.jwtService.GenerateAccessToken(session.User)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo renovar la sesión.", err)
	}

	refreshToken, refreshHash, expiresAt, err := r.jwtService.GenerateRefreshToken()
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo renovar la sesión.", err)
	}

	newSession := &entities.UserSession{
		UserID:           session.UserID,
		SessionTokenHash: refreshHash,
		ExpiresAt:        expiresAt,
		IPAddress:        session.IPAddress,
		UserAgent:        session.UserAgent,
	}
	rotated, err := r.userRepo.RotateSession(ctx, tokenHash, newSession)
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo renovar la sesión.", err)
	}
	if !rotated {
		return response.Fail(c, http.StatusUnauthorized, "Tu sesión expiró. Iniciá sesión de nuevo.")
	}

	return c.JSON(http.StatusOK, commands.AuthResultDTO{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    expiresIn,
		TokenType:    "Bearer",
		User:         commands.ToAuthUserDTO(session.User),
	})
}

// Logout maneja POST /api/v1/auth/logout. Revoca el refresh token presentado.
// Es idempotente: un token ya revocado o inexistente también devuelve 204.
func (r *AuthRouter) Logout(c *echo.Context) error {
	var req RefreshTokenRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	token := strings.TrimSpace(req.RefreshToken)
	if token == "" {
		return response.Fail(c, http.StatusBadRequest, "No se recibió la sesión a cerrar.")
	}

	if err := r.userRepo.RevokeSession(c.Request().Context(), security.HashToken(token)); err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudo cerrar la sesión.", err)
	}

	return c.NoContent(http.StatusNoContent)
}

type UpdateProfileRequest struct {
	Name          string  `json:"name"`
	LearningLevel string  `json:"learning_level"`
	AvatarURL     *string `json:"avatar_url"`
}

// DeleteMe maneja DELETE /api/v1/users/me: elimina la cuenta propia del usuario autenticado.
func (r *AuthRouter) DeleteMe(c *echo.Context) error {
	userIDVal := c.Get("user_id")
	userID, ok := userIDVal.(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	if r.deleteAccountHandler == nil {
		return response.Fail(c, http.StatusServiceUnavailable, "No se pudo eliminar tu cuenta en este momento.")
	}
	if err := r.deleteAccountHandler.Handle(c.Request().Context(), commands.DeleteMyAccountCommand{UserID: userID}); err != nil {
		if errors.Is(err, commands.ErrAccountNotFound) {
			return response.Fail(c, http.StatusNotFound, "Cuenta no encontrada.")
		}
		log.Printf("delete account: %v", err)
		return response.Fail(c, http.StatusServiceUnavailable, "No se pudo eliminar tu cuenta en este momento.")
	}
	r.InvalidateUserCache(userID)
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": map[string]any{"deleted": true}})
}

// UpdateMe maneja PATCH /api/v1/users/me para actualizar nombre, nivel y avatar del usuario autenticado.
func (r *AuthRouter) UpdateMe(c *echo.Context) error {
	userIDVal := c.Get("user_id")
	userID, ok := userIDVal.(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	var req UpdateProfileRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	handler := commands.NewUpdateProfileHandler(r.userRepo)
	updated, err := handler.Handle(c.Request().Context(), commands.UpdateProfileCommand{
		UserID:        userID,
		Name:          req.Name,
		LearningLevel: req.LearningLevel,
		AvatarURL:     req.AvatarURL,
	})
	if err != nil {
		if errors.Is(err, commands.ErrInvalidProfileName) || errors.Is(err, commands.ErrInvalidProfileLevel) {
			return response.Fail(c, http.StatusBadRequest, err.Error())
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.Fail(c, http.StatusNotFound, "No se encontró el usuario.")
		}
		return response.Error(c, http.StatusInternalServerError, "No se pudo actualizar tu perfil.", err)
	}

	r.userCache.Delete(userID)

	return c.JSON(http.StatusOK, map[string]any{
		"user": updated,
	})
}
