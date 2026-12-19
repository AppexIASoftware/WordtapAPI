package main

import (
	"fmt"
	"go/ast"
	"reflect"
	"strconv"
	"strings"
)

func localStructs(files []*ast.File) map[string]*ast.StructType {
	result := map[string]*ast.StructType{}
	for _, file := range files {
		for _, declaration := range file.Decls {
			group, ok := declaration.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range group.Specs {
				if typ, ok := spec.(*ast.TypeSpec); ok {
					if fields, ok := typ.Type.(*ast.StructType); ok {
						result[typ.Name.Name] = fields
					}
				}
			}
		}
	}
	return result
}

func dtoRequest(annotation string, types map[string]*ast.StructType) (object, error) {
	fields := strings.Fields(annotation)
	if len(fields) < 2 {
		return nil, fmt.Errorf("expected DTO, required or optional, and optional required JSON field names")
	}
	dto := types[fields[0]]
	if dto == nil || (fields[1] != "required" && fields[1] != "optional") {
		return nil, fmt.Errorf("unknown local DTO or request requirement: %s", annotation)
	}
	schema, err := dtoSchema(fields[0], dto, fields[2:])
	if err != nil {
		return nil, err
	}
	return object{"required": fields[1] == "required", "content": object{
		"application/json": object{"schema": schema},
	}}, nil
}

func dtoSchema(typeName string, dto *ast.StructType, required []string) (object, error) {
	properties := object{}
	for _, field := range dto.Fields.List {
		if len(field.Names) != 1 {
			return nil, fmt.Errorf("%s needs an explicit schema", typeName)
		}
		if !field.Names[0].IsExported() {
			continue
		}
		name := field.Names[0].Name
		if field.Tag != nil {
			tag, err := strconv.Unquote(field.Tag.Value)
			if err != nil {
				return nil, err
			}
			key, options, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
			if key == "-" {
				continue
			}
			if strings.Contains(","+options+",", ",string,") {
				return nil, fmt.Errorf("%s.%s needs an explicit schema", typeName, name)
			}
			if key != "" {
				name = key
			}
		}
		schema, err := scalar(field.Type)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", typeName, name, err)
		}
		properties[name] = schema
	}
	schema := object{"type": "object", "properties": properties}
	if len(required) > 0 {
		for _, name := range required {
			if properties[name] == nil {
				return nil, fmt.Errorf("%s lacks required JSON field %s", typeName, name)
			}
		}
		schema["required"] = required
	}
	return schema, nil
}

func scalar(expr ast.Expr) (object, error) {
	schema := object{}
	if pointer, ok := expr.(*ast.StarExpr); ok {
		schema["nullable"] = true
		expr = pointer.X
	}
	typ, ok := expr.(*ast.Ident)
	if !ok {
		return nil, fmt.Errorf("use an explicit schema for non-scalar fields")
	}
	switch typ.Name {
	case "string":
		schema["type"] = "string"
	case "bool":
		schema["type"] = "boolean"
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
		schema["type"] = "integer"
	case "float32", "float64":
		schema["type"] = "number"
	default:
		return nil, fmt.Errorf("use an explicit schema for type %s", typ.Name)
	}
	return schema, nil
}
