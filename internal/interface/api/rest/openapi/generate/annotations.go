package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"strings"
)

type operation struct {
	path, method string
	value        object
}

func readAnnotations(doc *ast.CommentGroup, types map[string]*ast.StructType, schemas map[string]json.RawMessage) ([]operation, error) {
	var operations []operation
	op := object{}
	for _, comment := range doc.List {
		line := strings.TrimSpace(strings.TrimPrefix(comment.Text, "//"))
		key, text, _ := strings.Cut(line, " ")
		text = strings.TrimSpace(text)
		var err error
		switch key {
		case "@Schema":
			err = addSchema(text, schemas)
		case "@SchemaDTO":
			err = addSchemaDTO(text, types, schemas)
		case "@Summary", "@Description", "@ID", "@Tags", "@Security", "@Params", "@Request", "@RequestDTO", "@Responses":
			err = readField(op, key, text, types)
		case "@Operation":
			if len(op) != 0 {
				return nil, fmt.Errorf("@Operation cannot follow an incomplete @Router block")
			}
			method, tail, _ := strings.Cut(text, " ")
			path, raw, _ := strings.Cut(tail, " ")
			if err = json.Unmarshal([]byte(raw), &op); err == nil {
				var entry operation
				entry, err = finish(path, method, op)
				operations = append(operations, entry)
			}
			op = object{}
		case "@Router":
			path, method, _ := strings.Cut(text, " ")
			var entry operation
			entry, err = finish(path, strings.Trim(strings.TrimSpace(method), "[]"), op)
			operations = append(operations, entry)
			op = object{}
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	if len(op) != 0 {
		return nil, fmt.Errorf("missing @Router for operation")
	}
	return operations, nil
}

func addSchema(text string, schemas map[string]json.RawMessage) error {
	name, raw, _ := strings.Cut(text, " ")
	if name == "" || !strings.HasPrefix(strings.TrimSpace(raw), "{") || !json.Valid([]byte(raw)) {
		return fmt.Errorf("expected a schema name followed by a JSON object")
	}
	if _, exists := schemas[name]; exists {
		return fmt.Errorf("duplicate schema %s", name)
	}
	schemas[name] = json.RawMessage(raw)
	return nil
}

func addSchemaDTO(text string, types map[string]*ast.StructType, schemas map[string]json.RawMessage) error {
	fields := strings.Fields(text)
	if len(fields) != 2 || types[fields[1]] == nil {
		return fmt.Errorf("expected a schema name and a local DTO")
	}
	schema, err := dtoSchema(fields[1], types[fields[1]], nil)
	if err != nil {
		return err
	}
	schema["title"] = fields[1]
	raw, err := json.Marshal(schema)
	if err != nil {
		return err
	}
	return addSchema(fields[0]+" "+string(raw), schemas)
}

func readField(op object, tag, text string, types map[string]*ast.StructType) error {
	if text == "" {
		return fmt.Errorf("missing annotation value")
	}
	fields := map[string]string{
		"@Summary": "summary", "@Description": "description", "@ID": "operationId",
		"@Tags": "tags", "@Security": "security", "@Params": "parameters",
		"@Request": "requestBody", "@RequestDTO": "requestBody", "@Responses": "responses",
	}
	key := fields[tag]
	if _, exists := op[key]; exists {
		return fmt.Errorf("duplicate %s", key)
	}
	switch tag {
	case "@Summary", "@Description", "@ID":
		op[key] = text
	case "@Tags":
		op[key] = strings.Split(text, ", ")
	case "@Security":
		switch text {
		case "Public":
			op[key] = []object{}
		case "BearerAuth":
			op[key] = []object{{"BearerAuth": []string{}}}
		default:
			return fmt.Errorf("unknown authentication scheme %q", text)
		}
	case "@RequestDTO":
		request, err := dtoRequest(text, types)
		if err != nil {
			return err
		}
		op[key] = request
	default:
		if !json.Valid([]byte(text)) {
			return fmt.Errorf("invalid JSON")
		}
		op[key] = json.RawMessage(text)
	}
	return nil
}

func finish(path, method string, value object) (operation, error) {
	method = strings.ToLower(method)
	switch method {
	case "get", "post", "put", "patch", "delete", "head", "options", "trace":
	default:
		return operation{}, fmt.Errorf("invalid HTTP method %q", method)
	}
	if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, " \t") {
		return operation{}, fmt.Errorf("invalid route %q", path)
	}
	for _, key := range []string{"summary", "description", "operationId"} {
		if text, ok := value[key].(string); !ok || text == "" {
			return operation{}, fmt.Errorf("%s %s needs %s", method, path, key)
		}
	}
	for _, key := range []string{"tags", "security", "responses"} {
		if value[key] == nil {
			return operation{}, fmt.Errorf("%s %s needs %s", method, path, key)
		}
	}
	return operation{path: path, method: method, value: value}, nil
}
