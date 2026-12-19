package vocabulary

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/vocabulary/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type VocabularyRouter struct {
	searchHandler *queries.SearchVocabularyHandler
}

func NewVocabularyRouter(searchHandler *queries.SearchVocabularyHandler) *VocabularyRouter {
	return &VocabularyRouter{
		searchHandler: searchHandler,
	}
}

func (r *VocabularyRouter) RegisterRoutes(v1 *echo.Group, authRequired echo.MiddlewareFunc, extraMiddleware ...echo.MiddlewareFunc) {
	vocab := v1.Group("/vocabulary")
	vocab.Use(append([]echo.MiddlewareFunc{authRequired}, extraMiddleware...)...)
	vocab.GET("/search", r.Search)
}

// @Schema VocabularySearchResultItem {"properties":{"explanation":{"nullable":true,"type":"string"},"id":{"type":"string"},"lang_pair":{"type":"string"},"quality":{"type":"integer"},"translation":{"type":"string"},"word":{"type":"string"}},"title":"VocabularySearchResultItem","type":"object"}
// @Tags Vocabulario y repaso
// @Summary Buscar vocabulary/search
// @Description Acceso: sesión Bearer requerida. Implementación: `internal/interface/api/rest/routes/vocabulary/vocabulary_router.go:Search`.
// @ID get_api_v1_vocabulary_search
// @Security BearerAuth
// @Params [{"name":"q","in":"query","schema":{"type":"string"}},{"name":"langpair","in":"query","schema":{"type":"string"}},{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"offset","in":"query","schema":{"type":"integer"}}]
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"nullable":true,"properties":{"items":{"items":{"$ref":"#/components/schemas/VocabularySearchResultItem"},"nullable":true,"type":"array"},"total":{"type":"integer"}},"title":"VocabularySearchResult","type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/vocabulary/search [get]
func (r *VocabularyRouter) Search(c *echo.Context) error {
	term := c.QueryParam("q")
	langPair := c.QueryParam("langpair")
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	offset, _ := strconv.Atoi(c.QueryParam("offset"))

	res, err := r.searchHandler.Handle(c.Request().Context(), queries.SearchVocabularyQuery{
		Term:     term,
		LangPair: langPair,
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo realizar la búsqueda de vocabulario.", err)
	}

	return c.JSON(http.StatusOK, res)
}
