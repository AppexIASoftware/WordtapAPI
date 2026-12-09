package legal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	legalapp "github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

type stubLegalStore struct {
	docs        []entities.LegalDocument
	acceptances map[string]entities.LegalAcceptance
}

func newStubLegalStore() *stubLegalStore {
	return &stubLegalStore{acceptances: make(map[string]entities.LegalAcceptance)}
}

func (s *stubLegalStore) Publish(_ context.Context, doc entities.LegalDocument) (entities.LegalDocument, error) {
	maxVersion := 0
	for i := range s.docs {
		if s.docs[i].Slug == doc.Slug {
			if s.docs[i].Version > maxVersion {
				maxVersion = s.docs[i].Version
			}
			s.docs[i].IsCurrent = false
		}
	}
	doc.Version = maxVersion + 1
	doc.IsCurrent = true
	s.docs = append(s.docs, doc)
	return doc, nil
}

func (s *stubLegalStore) CurrentDocuments(_ context.Context, includeBody bool) ([]legalapp.CurrentDocument, error) {
	out := []legalapp.CurrentDocument{}
	for _, doc := range s.docs {
		if !doc.IsCurrent {
			continue
		}
		current := legalapp.CurrentDocument{Slug: doc.Slug, Version: doc.Version, Title: doc.Title, PublishedAt: doc.PublishedAt}
		if includeBody {
			current.BodyMarkdown = doc.BodyMarkdown
		}
		out = append(out, current)
	}
	return out, nil
}

func (s *stubLegalStore) RecordAcceptance(_ context.Context, acc entities.LegalAcceptance) error {
	isCurrent := false
	for _, doc := range s.docs {
		if doc.Slug == acc.Slug && doc.Version == acc.Version && doc.IsCurrent {
			isCurrent = true
		}
	}
	if !isCurrent {
		return legalapp.ErrLegalVersionNotCurrent
	}
	key := acc.UserID + "|" + acc.Slug + "|" + strconv.Itoa(acc.Version)
	if _, exists := s.acceptances[key]; !exists {
		s.acceptances[key] = acc
	}
	return nil
}

func (s *stubLegalStore) ListAcceptances(_ context.Context, userID string) ([]entities.LegalAcceptance, error) {
	out := []entities.LegalAcceptance{}
	for _, acc := range s.acceptances {
		if acc.UserID == userID {
			out = append(out, acc)
		}
	}
	return out, nil
}

func legalTestEcho(store *stubLegalStore) *echo.Echo {
	e := echo.New()
	auth := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if id := c.Request().Header.Get("X-Test-User"); id != "" {
				c.Set("user_id", id)
			}
			return next(c)
		}
	}
	adminOnly := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c.Request().Header.Get("X-Test-Role") != "admin" {
				return c.NoContent(http.StatusForbidden)
			}
			return next(c)
		}
	}
	NewRouter(
		commands.NewPublishLegalDocumentHandler(store),
		commands.NewAcceptLegalHandler(store),
		queries.NewGetCurrentLegalHandler(store),
		queries.NewListMyAcceptancesHandler(store),
	).RegisterRoutes(e.Group("/api/v1"), auth, adminOnly)
	return e
}

func legalRequest(e *echo.Echo, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestLegalRoutesPublicAcceptAndAdminPublish(t *testing.T) {
	store := newStubLegalStore()
	e := legalTestEcho(store)
	admin := map[string]string{"X-Test-Role": "admin"}
	student := map[string]string{"X-Test-User": "u1"}

	// Publishing requires the admin role.
	rec := legalRequest(e, http.MethodPost, "/api/v1/admin/legal/documents", `{"slug":"privacidad","title":"Política de privacidad","body_markdown":"# Privacidad"}`, student)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin publish: status=%d body=%s", rec.Code, rec.Body)
	}

	rec = legalRequest(e, http.MethodPost, "/api/v1/admin/legal/documents", `{"slug":"privacidad","title":"Política de privacidad","body_markdown":"# Privacidad"}`, admin)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"version":1`) || strings.Contains(rec.Body.String(), "body_markdown") {
		t.Fatalf("admin publish: status=%d body=%s", rec.Code, rec.Body)
	}

	// Public current list works without any auth header.
	rec = legalRequest(e, http.MethodGet, "/api/v1/legal/current", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"slug":"privacidad"`) || strings.Contains(rec.Body.String(), "body_markdown") {
		t.Fatalf("public current: status=%d body=%s", rec.Code, rec.Body)
	}

	// Acceptance requires session identity.
	rec = legalRequest(e, http.MethodPost, "/api/v1/legal/acceptances", `{"slug":"privacidad","version":1,"source":"signup"}`, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous accept: status=%d body=%s", rec.Code, rec.Body)
	}

	rec = legalRequest(e, http.MethodPost, "/api/v1/legal/acceptances", `{"slug":"privacidad","version":1,"source":"signup"}`, student)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"accepted":true`) {
		t.Fatalf("accept current: status=%d body=%s", rec.Code, rec.Body)
	}

	rec = legalRequest(e, http.MethodGet, "/api/v1/legal/acceptances", "", student)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"slug":"privacidad"`) || !strings.Contains(rec.Body.String(), `"version":1`) {
		t.Fatalf("list mine: status=%d body=%s", rec.Code, rec.Body)
	}
}
