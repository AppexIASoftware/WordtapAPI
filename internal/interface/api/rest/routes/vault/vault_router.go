package vault

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/vault/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/vault/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/auditlog"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type VaultRouter struct {
	listTypesHandler      *queries.ListVaultTypesHandler
	listCategoriesHandler *queries.ListVaultCategoriesHandler
	createCategoryHandler *commands.CreateVaultCategoryHandler
	listItemsHandler      *queries.ListVaultItemsHandler
	createItemHandler     *commands.CreateVaultItemHandler
	updateItemHandler     *commands.UpdateVaultItemHandler
	deleteItemHandler     *commands.DeleteVaultItemHandler
	auditRepo             domainRepo.AuditRepository
}

func NewVaultRouter(
	listTypesHandler *queries.ListVaultTypesHandler,
	listCategoriesHandler *queries.ListVaultCategoriesHandler,
	createCategoryHandler *commands.CreateVaultCategoryHandler,
	listItemsHandler *queries.ListVaultItemsHandler,
	createItemHandler *commands.CreateVaultItemHandler,
	updateItemHandler *commands.UpdateVaultItemHandler,
	deleteItemHandler *commands.DeleteVaultItemHandler,
) *VaultRouter {
	return &VaultRouter{
		listTypesHandler:      listTypesHandler,
		listCategoriesHandler: listCategoriesHandler,
		createCategoryHandler: createCategoryHandler,
		listItemsHandler:      listItemsHandler,
		createItemHandler:     createItemHandler,
		updateItemHandler:     updateItemHandler,
		deleteItemHandler:     deleteItemHandler,
	}
}

// WithAuditRepo attaches an optional AuditRepository for official vault mutations.
func (r *VaultRouter) WithAuditRepo(repo domainRepo.AuditRepository) *VaultRouter {
	r.auditRepo = repo
	return r
}

func (r *VaultRouter) RegisterRoutes(
	v1 *echo.Group,
	authRequired echo.MiddlewareFunc,
	staffRoles echo.MiddlewareFunc,
	adminOrModerator echo.MiddlewareFunc,
	instructorOrAdmin echo.MiddlewareFunc,
) {
	// 1. Banco Oficial Wordtap (Público / Curado por lingüistas)
	vaultGroup := v1.Group("/vault")
	vaultGroup.Use(authRequired)
	vaultGroup.GET("/types", r.ListTypes, staffRoles)
	vaultGroup.GET("/categories", r.ListCategories, staffRoles)
	vaultGroup.POST("/categories", r.CreateCategory, staffRoles)
	vaultGroup.GET("/items", r.ListOfficialItems, staffRoles)
	vaultGroup.POST("/items", r.CreateOfficialItem, adminOrModerator)
	vaultGroup.PUT("/items/:id", r.UpdateOfficialItem, adminOrModerator)
	vaultGroup.DELETE("/items/:id", r.DeleteOfficialItem, adminOrModerator)

	// 2. Biblioteca Privada del Docente (Aislada por usuario)
	teacherVaultGroup := v1.Group("/teacher/vault")
	teacherVaultGroup.Use(authRequired, instructorOrAdmin)
	teacherVaultGroup.GET("/items", r.ListTeacherPrivateItems)
	teacherVaultGroup.POST("/items", r.CreateTeacherPrivateItem)
	teacherVaultGroup.PUT("/items/:id", r.UpdateTeacherPrivateItem)
	teacherVaultGroup.DELETE("/items/:id", r.DeleteTeacherPrivateItem)
}

type CreateVaultItemRequest struct {
	BankType    string  `json:"bank_type"`
	CategoryID  *string `json:"category_id"`
	PromptText  string  `json:"prompt_text"`
	TargetText  string  `json:"target_text"`
	IPA         *string `json:"ipa"`
	CEFRLevel   string  `json:"cefr_level"`
	Difficulty  int     `json:"difficulty"`
	Explanation *string `json:"explanation"`
	Metadata    string  `json:"metadata"`
}

type UpdateVaultItemRequest struct {
	BankType    *string `json:"bank_type"`
	CategoryID  entities.OptionalString `json:"category_id"`
	PromptText  *string `json:"prompt_text"`
	TargetText  *string `json:"target_text"`
	IPA         *string `json:"ipa"`
	CEFRLevel   *string `json:"cefr_level"`
	Difficulty  *int    `json:"difficulty"`
	Explanation *string `json:"explanation"`
	Metadata    *string `json:"metadata"`
}

// @Schema ContentBankTypeForGetVaultTypesResponse {"properties":{"color_theme":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"description":{"nullable":true,"type":"string"},"display_name":{"type":"string"},"is_active":{"type":"boolean"},"slug":{"type":"string"}},"title":"ContentBankTypeForGetVaultTypesResponse","type":"object"}
// @Operation get /api/v1/vault/types {"tags":["Content Vault"],"summary":"Listar vault/types","description":"Acceso: sesión Bearer requerida. Docente, administrador o moderador. Implementación: `internal/interface/api/rest/routes/vault/vault_router.go:ListTypes`.","operationId":"get_api_v1_vault_types","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"items":{"$ref":"#/components/schemas/ContentBankTypeForGetVaultTypesResponse"},"nullable":true,"type":"array"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}}
func (r *VaultRouter) ListTypes(c *echo.Context) error {
	types, err := r.listTypesHandler.Handle(c.Request().Context())
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar los tipos de contenido.", err)
	}
	return c.JSON(http.StatusOK, types)
}

// @Schema ContentCategoryForGetVaultCategoriesResponse {"properties":{"created_at":{"format":"date-time","type":"string"},"description":{"nullable":true,"type":"string"},"id":{"type":"string"},"is_active":{"type":"boolean"},"name":{"type":"string"},"slug":{"type":"string"}},"title":"ContentCategoryForGetVaultCategoriesResponse","type":"object"}
// @Operation get /api/v1/vault/categories {"tags":["Content Vault"],"summary":"Listar vault/categories","description":"Acceso: sesión Bearer requerida. Docente, administrador o moderador. Implementación: `internal/interface/api/rest/routes/vault/vault_router.go:ListCategories`.","operationId":"get_api_v1_vault_categories","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"items":{"$ref":"#/components/schemas/ContentCategoryForGetVaultCategoriesResponse"},"nullable":true,"type":"array"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}}
func (r *VaultRouter) ListCategories(c *echo.Context) error {
	categories, err := r.listCategoriesHandler.Handle(c.Request().Context())
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar las categorías de contenido.", err)
	}
	return c.JSON(http.StatusOK, categories)
}

type CreateVaultCategoryRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

// @Schema ContentCategoryForPostVaultCategoriesResponse {"nullable":true,"properties":{"created_at":{"format":"date-time","type":"string"},"description":{"nullable":true,"type":"string"},"id":{"type":"string"},"is_active":{"type":"boolean"},"name":{"type":"string"},"slug":{"type":"string"}},"title":"ContentCategoryForPostVaultCategoriesResponse","type":"object"}
// @Operation post /api/v1/vault/categories {"tags":["Content Vault"],"summary":"Crear vault/categories","description":"Acceso: sesión Bearer requerida. Docente, administrador o moderador. Implementación: `internal/interface/api/rest/routes/vault/vault_router.go:CreateCategory`.","operationId":"post_api_v1_vault_categories","security":[{"BearerAuth":[]}],"responses":{"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/ContentCategoryForPostVaultCategoriesResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}},"requestBody":{"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"name":{"type":"string"},"description":{"type":"string","nullable":true}}}}}}}
func (r *VaultRouter) CreateCategory(c *echo.Context) error {
	var req CreateVaultCategoryRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Datos de categoría inválidos.", err)
	}

	category, err := r.createCategoryHandler.Handle(c.Request().Context(), commands.CreateVaultCategoryCommand{
		Name:        req.Name,
		Description: req.Description,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo crear la categoría.", err)
	}

	return c.JSON(http.StatusCreated, category)
}

// @Operation get /api/v1/vault/items {"tags":["Content Vault"],"summary":"Listar vault/items","description":"Acceso: sesión Bearer requerida. Docente, administrador o moderador. Implementación: `internal/interface/api/rest/routes/vault/vault_router.go:ListOfficialItems`.","operationId":"get_api_v1_vault_items","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"nullable":true,"properties":{"items":{"items":{"$ref":"#/components/schemas/ContentBankItemForGetVaultItemsResponse"},"nullable":true,"type":"array"},"total":{"type":"integer"}},"title":"ListVaultItemsResult","type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}},"parameters":[{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"offset","in":"query","schema":{"type":"integer"}},{"name":"difficulty","in":"query","schema":{"type":"integer"}},{"name":"bank_type","in":"query","schema":{"type":"string"}},{"name":"category_id","in":"query","schema":{"type":"string"}},{"name":"category","in":"query","schema":{"type":"string"}},{"name":"cefr_level","in":"query","schema":{"type":"string"}},{"name":"q","in":"query","schema":{"type":"string"}}]}
func (r *VaultRouter) ListOfficialItems(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)

	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	offset, _ := strconv.Atoi(c.QueryParam("offset"))

	var diffPtr *int
	if diffStr := c.QueryParam("difficulty"); diffStr != "" && diffStr != "all" {
		if d, err := strconv.Atoi(diffStr); err == nil && d > 0 {
			diffPtr = &d
		}
	}

	var bankTypePtr *string
	if bt := c.QueryParam("bank_type"); bt != "" && bt != "all" {
		bankTypePtr = &bt
	}

	var categoryIDPtr *string
	if cat := c.QueryParam("category_id"); cat != "" && cat != "all" {
		categoryIDPtr = &cat
	} else if catSlug := c.QueryParam("category"); catSlug != "" && catSlug != "all" {
		categoryIDPtr = &catSlug
	}

	var cefrPtr *string
	if cefr := c.QueryParam("cefr_level"); cefr != "" && cefr != "all" {
		cefrPtr = &cefr
	}

	var searchPtr *string
	if q := c.QueryParam("q"); q != "" {
		searchPtr = &q
	}

	res, err := r.listItemsHandler.Handle(c.Request().Context(), queries.ListVaultItemsQuery{
		BankType:    bankTypePtr,
		CategoryID:  categoryIDPtr,
		CEFRLevel:   cefrPtr,
		Difficulty:  diffPtr,
		Search:      searchPtr,
		OnlyMine:    false,
		RequesterID: userID,
		Role:        entities.UserRole(roleStr),
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar los ítems de la bóveda.", err)
	}
	return c.JSON(http.StatusOK, res)
}

// @Operation post /api/v1/vault/items {"tags":["Content Vault"],"summary":"Crear vault/items","description":"Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/vault/vault_router.go:CreateOfficialItem`.","operationId":"post_api_v1_vault_items","security":[{"BearerAuth":[]}],"responses":{"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/ContentBankItemForPostVaultItemsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}},"requestBody":{"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostVaultItemsRequest"}}}}}
func (r *VaultRouter) CreateOfficialItem(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)

	var req CreateVaultItemRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	item, err := r.createItemHandler.Handle(c.Request().Context(), commands.CreateVaultItemCommand{
		BankType:    req.BankType,
		CategoryID:  req.CategoryID,
		PromptText:  req.PromptText,
		TargetText:  req.TargetText,
		IPA:         req.IPA,
		CEFRLevel:   req.CEFRLevel,
		Difficulty:  req.Difficulty,
		Explanation: req.Explanation,
		Metadata:    req.Metadata,
		IsOfficial:  true,
		RequesterID: userID,
		Role:        entities.UserRole(roleStr),
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo crear el ítem.", err)
	}
	auditlog.Record(c, r.auditRepo, "VAULT_ITEM_CREATE", "vault_item", item.ID, map[string]any{
		"summary":     "Creó ítem oficial en Content Vault",
		"target_text": item.TargetText,
		"bank_type":   item.BankType,
	})
	return c.JSON(http.StatusCreated, item)
}

// @Operation put /api/v1/vault/items/{id} {"tags":["Content Vault"],"summary":"Actualizar vault/items/{id}","description":"Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/vault/vault_router.go:UpdateOfficialItem`.","operationId":"put_api_v1_vault_items_id","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/ContentBankItemForPostVaultItemsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}},"parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}],"requestBody":{"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PutVaultItemsByIdRequest"}}}}}
func (r *VaultRouter) UpdateOfficialItem(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)
	id := c.Param("id")

	var req UpdateVaultItemRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	item, err := r.updateItemHandler.Handle(c.Request().Context(), commands.UpdateVaultItemCommand{
		ID:          id,
		BankType:    req.BankType,
		CategoryID:  req.CategoryID.Value,
		CategoryIDSet: req.CategoryID.Set,
		PromptText:  req.PromptText,
		TargetText:  req.TargetText,
		IPA:         req.IPA,
		CEFRLevel:   req.CEFRLevel,
		Difficulty:  req.Difficulty,
		Explanation: req.Explanation,
		Metadata:    req.Metadata,
		RequesterID: userID,
		Role:        entities.UserRole(roleStr),
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo actualizar el ítem.", err)
	}
	auditlog.Record(c, r.auditRepo, "VAULT_ITEM_UPDATE", "vault_item", item.ID, map[string]any{
		"summary":     "Actualizó ítem oficial en Content Vault",
		"target_text": item.TargetText,
	})
	return c.JSON(http.StatusOK, item)
}

// @Operation delete /api/v1/vault/items/{id} {"tags":["Content Vault"],"summary":"Eliminar vault/items/{id}","description":"Acceso: sesión Bearer requerida. Administrador o moderador. Implementación: `internal/interface/api/rest/routes/vault/vault_router.go:DeleteOfficialItem`.","operationId":"delete_api_v1_vault_items_id","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"deleted":{"type":"boolean"},"id":{"type":"string"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}},"parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]}
func (r *VaultRouter) DeleteOfficialItem(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)
	id := c.Param("id")

	err := r.deleteItemHandler.Handle(c.Request().Context(), commands.DeleteVaultItemCommand{
		ID:          id,
		RequesterID: userID,
		Role:        entities.UserRole(roleStr),
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo eliminar el ítem.", err)
	}
	auditlog.Record(c, r.auditRepo, "VAULT_ITEM_DELETE", "vault_item", id, map[string]any{
		"summary": "Eliminó ítem oficial del Content Vault",
	})
	return c.JSON(http.StatusOK, map[string]any{"deleted": true, "id": id})
}

// @Schema ContentBankItemForGetVaultItemsResponse {"properties":{"author":{"$ref":"#/components/schemas/TeacherVaultAuthor"},"bank_type":{"type":"string"},"bank_type_ref":{"nullable":true,"properties":{"color_theme":{},"created_at":{},"description":{},"display_name":{},"is_active":{},"slug":{}},"title":"ContentBankType","type":"object"},"category":{"nullable":true,"properties":{"created_at":{},"description":{},"id":{},"is_active":{},"name":{},"slug":{}},"title":"ContentCategory","type":"object"},"category_id":{"nullable":true,"type":"string"},"cefr_level":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"created_by":{"nullable":true,"type":"string"},"difficulty":{"type":"integer"},"explanation":{"nullable":true,"type":"string"},"id":{"type":"string"},"ipa":{"nullable":true,"type":"string"},"metadata":{"type":"string"},"prompt_text":{"type":"string"},"source_lang":{"type":"string"},"status":{"type":"string"},"target_lang":{"type":"string"},"target_text":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"ContentBankItemForGetVaultItemsResponse","type":"object"}
// @Operation get /api/v1/teacher/vault/items {"tags":["Content Vault"],"summary":"Listar teacher/vault/items","description":"Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/vault/vault_router.go:ListTeacherPrivateItems`.","operationId":"get_api_v1_teacher_vault_items","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"nullable":true,"properties":{"items":{"items":{"$ref":"#/components/schemas/ContentBankItemForGetVaultItemsResponse"},"nullable":true,"type":"array"},"total":{"type":"integer"}},"title":"ListVaultItemsResult","type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"500":{"description":"Error interno.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}},"parameters":[{"name":"limit","in":"query","schema":{"type":"integer"}},{"name":"offset","in":"query","schema":{"type":"integer"}},{"name":"difficulty","in":"query","schema":{"type":"integer"}},{"name":"bank_type","in":"query","schema":{"type":"string"}},{"name":"category_id","in":"query","schema":{"type":"string"}},{"name":"category","in":"query","schema":{"type":"string"}},{"name":"cefr_level","in":"query","schema":{"type":"string"}},{"name":"q","in":"query","schema":{"type":"string"}}]}
func (r *VaultRouter) ListTeacherPrivateItems(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)

	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	offset, _ := strconv.Atoi(c.QueryParam("offset"))

	var diffPtr *int
	if diffStr := c.QueryParam("difficulty"); diffStr != "" && diffStr != "all" {
		if d, err := strconv.Atoi(diffStr); err == nil && d > 0 {
			diffPtr = &d
		}
	}

	var bankTypePtr *string
	if bt := c.QueryParam("bank_type"); bt != "" && bt != "all" {
		bankTypePtr = &bt
	}

	var categoryIDPtr *string
	if cat := c.QueryParam("category_id"); cat != "" && cat != "all" {
		categoryIDPtr = &cat
	} else if catSlug := c.QueryParam("category"); catSlug != "" && catSlug != "all" {
		categoryIDPtr = &catSlug
	}

	var cefrPtr *string
	if cefr := c.QueryParam("cefr_level"); cefr != "" && cefr != "all" {
		cefrPtr = &cefr
	}

	var searchPtr *string
	if q := c.QueryParam("q"); q != "" {
		searchPtr = &q
	}

	res, err := r.listItemsHandler.Handle(c.Request().Context(), queries.ListVaultItemsQuery{
		BankType:    bankTypePtr,
		CategoryID:  categoryIDPtr,
		CEFRLevel:   cefrPtr,
		Difficulty:  diffPtr,
		Search:      searchPtr,
		OnlyMine:    true,
		TeacherID:   userID,
		RequesterID: userID,
		Role:        entities.UserRole(roleStr),
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		return response.Error(c, http.StatusInternalServerError, "No se pudieron cargar tus ítems.", err)
	}
	return c.JSON(http.StatusOK, res)
}

// @Schema ContentBankItemForPostVaultItemsResponse {"nullable":true,"properties":{"author":{"$ref":"#/components/schemas/CurrentAccountUser"},"bank_type":{"type":"string"},"bank_type_ref":{"$ref":"#/components/schemas/ContentBankTypeForPostTeacherVaultItemsResponseBankTypeRef"},"category":{"$ref":"#/components/schemas/ContentCategoryForPostVaultCategoriesResponse"},"category_id":{"nullable":true,"type":"string"},"cefr_level":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"created_by":{"nullable":true,"type":"string"},"difficulty":{"type":"integer"},"explanation":{"nullable":true,"type":"string"},"id":{"type":"string"},"ipa":{"nullable":true,"type":"string"},"metadata":{"type":"string"},"prompt_text":{"type":"string"},"source_lang":{"type":"string"},"status":{"type":"string"},"target_lang":{"type":"string"},"target_text":{"type":"string"},"updated_at":{"format":"date-time","type":"string"}},"title":"ContentBankItemForPostVaultItemsResponse","type":"object"}
// @Schema PostVaultItemsRequest {"type":"object","properties":{"bank_type":{"type":"string"},"category_id":{"type":"string","nullable":true},"prompt_text":{"type":"string"},"target_text":{"type":"string"},"ipa":{"type":"string","nullable":true},"cefr_level":{"type":"string"},"difficulty":{"type":"integer"},"explanation":{"type":"string","nullable":true},"metadata":{"type":"string"}}}
// @Schema ContentBankTypeForPostTeacherVaultItemsResponseBankTypeRef {"nullable":true,"properties":{"color_theme":{"type":"string"},"created_at":{"format":"date-time","type":"string"},"description":{"nullable":true,"type":"string"},"display_name":{"type":"string"},"is_active":{"type":"boolean"},"slug":{"type":"string"}},"title":"ContentBankTypeForPostTeacherVaultItemsResponseBankTypeRef","type":"object"}
// @Operation post /api/v1/teacher/vault/items {"tags":["Content Vault"],"summary":"Crear teacher/vault/items","description":"Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/vault/vault_router.go:CreateTeacherPrivateItem`.","operationId":"post_api_v1_teacher_vault_items","security":[{"BearerAuth":[]}],"responses":{"201":{"description":"Recurso creado.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/ContentBankItemForPostVaultItemsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}},"requestBody":{"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostVaultItemsRequest"}}}}}
func (r *VaultRouter) CreateTeacherPrivateItem(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)

	var req CreateVaultItemRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	item, err := r.createItemHandler.Handle(c.Request().Context(), commands.CreateVaultItemCommand{
		BankType:    req.BankType,
		CategoryID:  req.CategoryID,
		PromptText:  req.PromptText,
		TargetText:  req.TargetText,
		IPA:         req.IPA,
		CEFRLevel:   req.CEFRLevel,
		Difficulty:  req.Difficulty,
		Explanation: req.Explanation,
		Metadata:    req.Metadata,
		IsOfficial:  false,
		RequesterID: userID,
		Role:        entities.UserRole(roleStr),
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo crear el ítem.", err)
	}
	return c.JSON(http.StatusCreated, item)
}

// @Schema PutVaultItemsByIdRequest {"type":"object","properties":{"bank_type":{"type":"string","nullable":true},"category_id":{"type":"object"},"prompt_text":{"type":"string","nullable":true},"target_text":{"type":"string","nullable":true},"ipa":{"type":"string","nullable":true},"cefr_level":{"type":"string","nullable":true},"difficulty":{"type":"integer","nullable":true},"explanation":{"type":"string","nullable":true},"metadata":{"type":"string","nullable":true}}}
// @Operation put /api/v1/teacher/vault/items/{id} {"tags":["Content Vault"],"summary":"Actualizar teacher/vault/items/{id}","description":"Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/vault/vault_router.go:UpdateTeacherPrivateItem`.","operationId":"put_api_v1_teacher_vault_items_id","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/ContentBankItemForPostVaultItemsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}},"parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}],"requestBody":{"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PutVaultItemsByIdRequest"}}}}}
func (r *VaultRouter) UpdateTeacherPrivateItem(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)
	id := c.Param("id")

	var req UpdateVaultItemRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Los datos enviados no son válidos.", err)
	}

	item, err := r.updateItemHandler.Handle(c.Request().Context(), commands.UpdateVaultItemCommand{
		ID:          id,
		BankType:    req.BankType,
		CategoryID:  req.CategoryID.Value,
		CategoryIDSet: req.CategoryID.Set,
		PromptText:  req.PromptText,
		TargetText:  req.TargetText,
		IPA:         req.IPA,
		CEFRLevel:   req.CEFRLevel,
		Difficulty:  req.Difficulty,
		Explanation: req.Explanation,
		Metadata:    req.Metadata,
		RequesterID: userID,
		Role:        entities.UserRole(roleStr),
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo actualizar el ítem.", err)
	}
	return c.JSON(http.StatusOK, item)
}

// @Operation delete /api/v1/teacher/vault/items/{id} {"tags":["Content Vault"],"summary":"Eliminar teacher/vault/items/{id}","description":"Acceso: sesión Bearer requerida. Docente o administrador. Implementación: `internal/interface/api/rest/routes/vault/vault_router.go:DeleteTeacherPrivateItem`.","operationId":"delete_api_v1_teacher_vault_items_id","security":[{"BearerAuth":[]}],"responses":{"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"deleted":{"type":"boolean"},"id":{"type":"string"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}},"parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]}
func (r *VaultRouter) DeleteTeacherPrivateItem(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)
	id := c.Param("id")

	err := r.deleteItemHandler.Handle(c.Request().Context(), commands.DeleteVaultItemCommand{
		ID:          id,
		RequesterID: userID,
		Role:        entities.UserRole(roleStr),
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudo eliminar el ítem.", err)
	}
	return c.JSON(http.StatusOK, map[string]any{"deleted": true, "id": id})
}
