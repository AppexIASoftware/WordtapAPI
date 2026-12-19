package rest_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest"
)

func TestSwaggerCoversRegisteredAPI(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "http://localhost:3000")
	t.Setenv("JWT_SECRET", "test-secret-key-at-least-32-chars-long")
	t.Setenv("GOOGLE_CLIENT_ID", "test-client-id.apps.googleusercontent.com")

	server, err := rest.NewServer(nil)
	if err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	server.App.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("Swagger returned HTTP %d", recorder.Code)
	}
	var spec struct {
		Paths map[string]map[string]struct {
			Summary    string            `json:"summary"`
			Security   []json.RawMessage `json:"security"`
			Parameters []struct {
				Name     string `json:"name"`
				In       string `json:"in"`
				Required bool   `json:"required"`
			} `json:"parameters"`
			Responses map[string]json.RawMessage `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}

	pathParameter := regexp.MustCompile(`:([[:alnum:]_]+)`)
	expected := make(map[string]bool)
	for _, route := range server.App.Router().Routes() {
		switch route.Method {
		case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions:
		default:
			continue
		}
		if !strings.HasPrefix(route.Path, "/api/v1/") && route.Path != "/health" && route.Path != "/healthz" {
			continue
		}
		path := pathParameter.ReplaceAllString(route.Path, `{$1}`)
		expected[route.Method+" "+path] = true
		operation, ok := spec.Paths[path][strings.ToLower(route.Method)]
		if !ok {
			t.Errorf("missing %s %s (%s)", route.Method, path, route.Name)
			continue
		}
		if operation.Summary == "" || operation.Security == nil {
			t.Errorf("%s %s needs a summary and explicit security", route.Method, path)
		}
		hasSuccess := false
		for status := range operation.Responses {
			code, err := strconv.Atoi(status)
			hasSuccess = hasSuccess || err == nil && code >= 200 && code < 300
		}
		if !hasSuccess {
			t.Errorf("%s %s lacks a success response", route.Method, path)
		}
		expectedParameters := make(map[string]bool)
		for _, match := range pathParameter.FindAllStringSubmatch(route.Path, -1) {
			expectedParameters[match[1]] = true
		}
		for _, parameter := range operation.Parameters {
			if parameter.In != "path" {
				continue
			}
			if !parameter.Required || !expectedParameters[parameter.Name] {
				t.Errorf("%s %s has an invalid path parameter %q", route.Method, path, parameter.Name)
			}
			delete(expectedParameters, parameter.Name)
		}
		for name := range expectedParameters {
			t.Errorf("%s %s lacks path parameter %q", route.Method, path, name)
		}
	}
	for path, operations := range spec.Paths {
		for method := range operations {
			key := strings.ToUpper(method) + " " + path
			if !expected[key] {
				t.Errorf("OpenAPI operation is not registered: %s", key)
			}
		}
	}
}
