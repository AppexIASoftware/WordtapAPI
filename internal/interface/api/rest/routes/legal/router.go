package legal

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/labstack/echo/v5"

	legalapp "github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

const maxLegalPayloadBytes = 1 << 20

// Router exposes legal documents: public current versions, authenticated acceptances, and admin publishing.
type Router struct {
	publish *commands.PublishLegalDocumentHandler
	accept  *commands.AcceptLegalHandler
	current *queries.GetCurrentLegalHandler
	mine    *queries.ListMyAcceptancesHandler
}

func NewRouter(
	publish *commands.PublishLegalDocumentHandler,
	accept *commands.AcceptLegalHandler,
	current *queries.GetCurrentLegalHandler,
	mine *queries.ListMyAcceptancesHandler,
) *Router {
	return &Router{publish: publish, accept: accept, current: current, mine: mine}
}

func (r *Router) RegisterRoutes(v1 *echo.Group, auth, adminOnly echo.MiddlewareFunc) {
	v1.GET("/legal/current", r.getCurrent)

	authGroup := v1.Group("/legal", auth)
	authGroup.POST("/acceptances", r.acceptDocument)
	authGroup.GET("/acceptances", r.listMine)

	adminGroup := v1.Group("/admin/legal", adminOnly)
	adminGroup.POST("/documents", r.publishDocument)
}

// @Schema CurrentDocument {"properties":{"body_markdown":{"type":"string"},"published_at":{"format":"date-time","type":"string"},"slug":{"type":"string"},"title":{"type":"string"},"version":{"type":"integer"}},"title":"CurrentDocument","type":"object"}
// @Tags Documentos legales
// @Summary Consultar los documentos legales vigentes
// @Description Acceso: sin sesión Bearer. Implementación: `internal/interface/api/rest/routes/legal/router.go:getCurrent`.
// @ID get_api_v1_legal_current
// @Security Public
// @Params [{"name":"body","in":"query","schema":{"type":"string"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"items":{"$ref":"#/components/schemas/CurrentDocument"},"nullable":true,"type":"array"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"409":{"description":"Conflicto con el estado actual.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"503":{"description":"Servicio no disponible.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/legal/current [get]
func (r *Router) getCurrent(c *echo.Context) error {
	docs, err := r.current.Handle(c.Request().Context(), queries.GetCurrentLegalQuery{
		IncludeBody: c.QueryParam("body") == "true",
	})
	if err != nil {
		return failLegal(c, err, "No se pudieron consultar los documentos legales.")
	}
	if docs == nil {
		docs = []legalapp.CurrentDocument{}
	}
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": docs})
}

// @Tags Documentos legales
// @Summary Aceptar una versión legal
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/legal/router.go:acceptDocument`.
// @ID post_api_v1_legal_acceptances
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"slug":{"type":"string"},"version":{"type":"integer"},"source":{"type":"string"}}}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"properties":{"accepted":{"type":"boolean"}},"type":"object"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"409":{"description":"Conflicto con el estado actual.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"503":{"description":"Servicio no disponible.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/legal/acceptances [post]
func (r *Router) acceptDocument(c *echo.Context) error {
	userID, err := requireLegalUserID(c)
	if err != nil {
		return err
	}
	var payload commands.AcceptLegalCommand
	if err := decodeLegalJSON(c.Request().Body, &payload); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Revisa los datos e intenta de nuevo.")
	}
	payload.UserID = userID
	if err := r.accept.Handle(c.Request().Context(), payload); err != nil {
		return failLegal(c, err, "No se pudo registrar tu aceptación.")
	}
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": map[string]any{"accepted": true}})
}

// @Schema LegalAcceptancesResponse {"anyOf":[{"properties":{"data":{"items":{},"nullable":true,"type":"array"},"success":{"type":"boolean"}},"type":"object"},{"properties":{"data":{"items":{"properties":{"accepted_at":{"format":"date-time","type":"string"},"slug":{"type":"string"},"source":{"type":"string"},"user_id":{"type":"string"},"version":{"type":"integer"}},"title":"LegalAcceptance","type":"object"},"nullable":true,"type":"array"},"success":{"type":"boolean"}},"type":"object"}]}
// @Tags Documentos legales
// @Summary Consultar las aceptaciones de la cuenta
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/legal/router.go:listMine`.
// @ID get_api_v1_legal_acceptances
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/LegalAcceptancesResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"409":{"description":"Conflicto con el estado actual.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"503":{"description":"Servicio no disponible.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/legal/acceptances [get]
func (r *Router) listMine(c *echo.Context) error {
	userID, err := requireLegalUserID(c)
	if err != nil {
		return err
	}
	rows, err := r.mine.Handle(c.Request().Context(), queries.ListMyAcceptancesQuery{UserID: userID})
	if err != nil {
		return failLegal(c, err, "No se pudieron consultar tus aceptaciones.")
	}
	if rows == nil {
		return c.JSON(http.StatusOK, map[string]any{"success": true, "data": []any{}})
	}
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": rows})
}

// @Schema PostAdminLegalDocumentsResponse {"properties":{"published_at":{"format":"date-time","type":"string"},"slug":{"type":"string"},"title":{"type":"string"},"version":{"type":"integer"}},"type":"object"}
// @Tags Documentos legales
// @Summary Publicar una versión legal
// @Description Acceso: sesión Bearer requerida. Administrador. Implementación: `internal/interface/api/rest/routes/legal/router.go:publishDocument`.
// @ID post_api_v1_admin_legal_documents
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"slug":{"type":"string"},"title":{"type":"string"},"body_markdown":{"type":"string"}}}}}}
// @Responses {"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/PostAdminLegalDocumentsResponse"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"409":{"description":"Conflicto con el estado actual.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"429":{"description":"Límite de solicitudes alcanzado."},"503":{"description":"Servicio no disponible.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/admin/legal/documents [post]
func (r *Router) publishDocument(c *echo.Context) error {
	var payload commands.PublishLegalDocumentCommand
	if err := decodeLegalJSON(c.Request().Body, &payload); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Revisa el documento e intenta de nuevo.")
	}
	doc, err := r.publish.Handle(c.Request().Context(), payload)
	if err != nil {
		return failLegal(c, err, "No se pudo publicar el documento.")
	}
	return c.JSON(http.StatusCreated, map[string]any{"success": true, "data": map[string]any{
		"slug":         doc.Slug,
		"version":      doc.Version,
		"title":        doc.Title,
		"published_at": doc.PublishedAt,
	}})
}

func failLegal(c *echo.Context, err error, fallback string) error {
	switch {
	case errors.Is(err, legalapp.ErrInvalidLegalDocument):
		return response.Fail(c, http.StatusBadRequest, "Revisa los datos e intenta de nuevo.")
	case errors.Is(err, legalapp.ErrLegalVersionNotCurrent):
		return response.Fail(c, http.StatusConflict, "Esa versión ya no está vigente. Actualiza la app e inténtalo de nuevo.")
	default:
		log.Printf("legal: %v", err)
		return response.Fail(c, http.StatusServiceUnavailable, fallback)
	}
}

func requireLegalUserID(c *echo.Context) (string, error) {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return "", response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	return userID, nil
}

func decodeLegalJSON(body io.Reader, dst any) error {
	data, err := io.ReadAll(io.LimitReader(body, maxLegalPayloadBytes+1))
	if err != nil || len(data) > maxLegalPayloadBytes {
		return errors.New("payload too large")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("trailing data")
	}
	return nil
}
