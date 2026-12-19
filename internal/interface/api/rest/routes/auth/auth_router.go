package auth

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/user/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/security"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type userCacheEntry struct {
	user      *entities.User
	expiresAt time.Time
}

type AuthRouter struct {
	loginWithGoogleHandler *commands.LoginWithGoogleHandler
	deleteAccountHandler   *commands.DeleteMyAccountHandler
	userRepo               repositories.UserRepository
	teacherAppRepo         repositories.TeacherApplicationRepository
	jwtService             *security.JWTService
	userCache              sync.Map
}

func NewAuthRouter(
	loginWithGoogleHandler *commands.LoginWithGoogleHandler,
	userRepo repositories.UserRepository,
	teacherAppRepo repositories.TeacherApplicationRepository,
	jwtService *security.JWTService,
) *AuthRouter {
	return &AuthRouter{
		loginWithGoogleHandler: loginWithGoogleHandler,
		userRepo:               userRepo,
		teacherAppRepo:         teacherAppRepo,
		jwtService:             jwtService,
	}
}

// WithDeleteAccountHandler habilita la baja de cuenta propia (DELETE /users/me).
func (r *AuthRouter) WithDeleteAccountHandler(handler *commands.DeleteMyAccountHandler) *AuthRouter {
	r.deleteAccountHandler = handler
	return r
}

// InvalidateUserCache elimina la entrada en caché del usuario tras actualizaciones externas de perfil.
func (r *AuthRouter) InvalidateUserCache(userID string) {
	if userID != "" {
		r.userCache.Delete(userID)
	}
}

// RegisterRoutes registra los endpoints del dominio de autenticación y usuarios.
func (r *AuthRouter) RegisterRoutes(v1 *echo.Group, authRequired echo.MiddlewareFunc, authRateLimit ...echo.MiddlewareFunc) {
	authGroup := v1.Group("/auth")
	if len(authRateLimit) > 0 {
		authGroup.Use(authRateLimit...)
	}
	authGroup.POST("/google", r.LoginWithGoogle)
	authGroup.POST("/refresh", r.Refresh)
	authGroup.POST("/logout", r.Logout)

	usersGroup := v1.Group("/users")
	usersGroup.Use(authRequired)
	usersGroup.GET("/me", r.GetMe)
	usersGroup.PATCH("/me", r.UpdateMe)
	if r.deleteAccountHandler != nil {
		usersGroup.DELETE("/me", r.DeleteMe)
	}
}

type GoogleLoginRequest struct {
	IDToken string `json:"id_token"`
}

// LoginWithGoogle maneja POST /api/v1/auth/google
// @Tags Sesión y cuenta
// @Summary Iniciar sesión con Google
// @Description Acceso: sin sesión Bearer. Implementación: `internal/interface/api/rest/routes/auth/auth_router.go:LoginWithGoogle`.
// @ID post_api_v1_auth_google
// @Security Public
// @RequestDTO GoogleLoginRequest required id_token
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"nullable":true,"properties":{"access_token":{"type":"string"},"expires_in":{"type":"integer"},"refresh_token":{"type":"string"},"token_type":{"type":"string"},"user":{"$ref":"#/components/schemas/AuthenticatedUserProfile"}},"title":"AuthResultDTO","type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"409":{"description":"Conflicto con el estado actual.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/auth/google [post]
func (r *AuthRouter) LoginWithGoogle(c *echo.Context) error {
	var req GoogleLoginRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	token := strings.TrimSpace(req.IDToken)
	if token == "" {
		return response.Fail(c, http.StatusBadRequest, "No se recibió la credencial de acceso.")
	}

	// Extraer y sanitizar IP de origen
	ip := c.Request().Header.Get("X-Forwarded-For")
	if ip != "" {
		ip = strings.TrimSpace(strings.Split(ip, ",")[0])
	}
	if ip == "" {
		ip = c.Request().RemoteAddr
	}
	if host, _, err := net.SplitHostPort(ip); err == nil {
		ip = host
	}

	ua := c.Request().UserAgent()

	ctx := c.Request().Context()
	result, err := r.loginWithGoogleHandler.Handle(ctx, commands.LoginWithGoogleCommand{
		IDToken:   token,
		IPAddress: ip,
		UserAgent: ua,
	})
	if err != nil {
		if errors.Is(err, commands.ErrGoogleEmailNotVerified) {
			return response.Fail(c, http.StatusForbidden, "Tu correo de Google no está verificado.")
		}
		if errors.Is(err, commands.ErrAccountLinkRequired) {
			return response.Fail(c, http.StatusConflict, "Ya existe una cuenta con ese correo. Iniciá sesión con tu método original o contactá a soporte para vincularla.")
		}
		if strings.HasPrefix(err.Error(), "account_suspended:") {
			reason := strings.TrimSpace(strings.TrimPrefix(err.Error(), "account_suspended:"))
			return c.JSON(http.StatusForbidden, map[string]any{
				"error":   "account_suspended",
				"message": suspendedAccountMessage("", reason),
				"reason":  reason,
			})
		}
		return response.Error(c, http.StatusUnauthorized, "No se pudo iniciar sesión.", err)
	}

	return c.JSON(http.StatusOK, result)
}

// GetMe maneja GET /api/v1/users/me (requiere autenticación Bearer JWT)
// @Schema UsersMeResponse {"anyOf":[{"properties":{"user":{"$ref":"#/components/schemas/CurrentAccountUser"}},"type":"object"},{"properties":{"access_token":{"type":"string"},"expires_in":{"type":"integer"},"user":{"$ref":"#/components/schemas/CurrentAccountUser"}},"type":"object"}]}
// @Tags Sesión y cuenta
// @Summary Consultar la cuenta autenticada
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/auth/auth_router.go:GetMe`.
// @ID get_api_v1_users_me
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/UsersMeResponse"}}}},"401":{"description":"No se pudo autenticar la solicitud.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"403":{"description":"Acceso denegado."},"404":{"description":"Recurso no encontrado.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/users/me [get]
func (r *AuthRouter) GetMe(c *echo.Context) error {
	userIDVal := c.Get("user_id")
	userID, ok := userIDVal.(string)
	if !ok || userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}

	ctx := c.Request().Context()
	var user *entities.User
	if val, ok := r.userCache.Load(userID); ok {
		entry := val.(userCacheEntry)
		if time.Now().Before(entry.expiresAt) {
			user = entry.user
		}
	}

	if user == nil {
		var err error
		user, err = r.userRepo.FindByID(ctx, userID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return response.Fail(c, http.StatusNotFound, "No se encontró el usuario.")
			}
			return response.Error(c, http.StatusInternalServerError, "No se pudo cargar tu perfil.", err)
		}

		if user.IsActive {
			r.userCache.Store(userID, userCacheEntry{
				user:      user,
				expiresAt: time.Now().Add(30 * time.Second),
			})
		}
	}

	if !user.IsActive {
		reason := "Suspensión administrativa preventiva"
		if r.teacherAppRepo != nil {
			if app, err := r.teacherAppRepo.FindByUserID(ctx, user.ID); err == nil && app != nil && app.RejectionReason != nil && *app.RejectionReason != "" {
				reason = *app.RejectionReason
			}
		}
		return c.JSON(http.StatusForbidden, map[string]any{
			"error":   "account_suspended",
			"message": suspendedAccountMessage(user.Role, reason),
			"reason":  reason,
		})
	}

	accessToken, expiresIn, err := r.jwtService.GenerateAccessToken(user)
	if err != nil {
		return c.JSON(http.StatusOK, map[string]any{
			"user": user,
		})
	}

	return c.JSON(http.StatusOK, map[string]any{
		"user":         user,
		"access_token": accessToken,
		"expires_in":   expiresIn,
	})
}
