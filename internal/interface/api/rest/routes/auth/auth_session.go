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
// @Schema AuthenticatedUserProfile {"properties":{"access_tier":{"type":"string"},"avatar_url":{"nullable":true,"type":"string"},"bio":{"nullable":true,"type":"string"},"email":{"type":"string"},"id":{"type":"string"},"learning_level":{"type":"string"},"name":{"type":"string"},"preferred_language":{"type":"string"},"role":{"type":"string"},"specialty":{"nullable":true,"type":"string"},"timezone":{"type":"string"}},"title":"AuthenticatedUserProfile","type":"object"}
// @Tags Sesión y cuenta
// @Summary Renovar la sesión
// @Description Acceso: sin sesión Bearer. Implementación: `internal/interface/api/rest/routes/auth/auth_session.go:Refresh`.
// @ID post_api_v1_auth_refresh
// @Security Public
// @RequestDTO RefreshTokenRequest required refresh_token
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"access_token":{"type":"string"},"expires_in":{"type":"integer"},"refresh_token":{"type":"string"},"token_type":{"type":"string"},"user":{"$ref":"#/components/schemas/AuthenticatedUserProfile"}},"title":"AuthResultDTO","type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/auth/refresh [post]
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
// @Tags Sesión y cuenta
// @Summary Cerrar la sesión
// @Description Acceso: sin sesión Bearer. Implementación: `internal/interface/api/rest/routes/auth/auth_session.go:Logout`.
// @ID post_api_v1_auth_logout
// @Security Public
// @RequestDTO RefreshTokenRequest required refresh_token
// @Responses {"204":{"description":"Operación exitosa sin cuerpo."},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/auth/logout [post]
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
// @Tags Sesión y cuenta
// @Summary Eliminar la cuenta autenticada
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/auth/auth_session.go:DeleteMe`.
// @ID delete_api_v1_users_me
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"properties":{"deleted":{"type":"boolean"}},"type":"object"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"503":{"description":"Servicio no disponible.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/users/me [delete]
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
// @Tags Sesión y cuenta
// @Summary Actualizar la cuenta autenticada
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/auth/auth_session.go:UpdateMe`.
// @ID patch_api_v1_users_me
// @Security BearerAuth
// @RequestDTO UpdateProfileRequest required
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"user":{"$ref":"#/components/schemas/UpdatedAccountProfile"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/users/me [patch]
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
