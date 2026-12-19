// Command generate builds the OpenAPI document from comments on REST handlers.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

type object = map[string]any

func main() {
	check := flag.Bool("check", false, "check the generated OpenAPI document")
	flag.Parse()
	log.SetFlags(0)
	if err := run(*check); err != nil {
		log.Fatal(err)
	}
}

func run(check bool) error {
	const output = "openapi.gen.json"
	raw, err := os.ReadFile("openapi.config.json")
	if err != nil {
		return err
	}
	var spec object
	if err := json.Unmarshal(raw, &spec); err != nil {
		return err
	}
	paths, schemas, err := collect("..")
	if err != nil {
		return err
	}
	components, ok := spec["components"].(map[string]any)
	if !ok || components["schemas"] != nil || spec["paths"] != nil {
		return fmt.Errorf("config must define components without schemas or paths")
	}
	spec["paths"], components["schemas"] = paths, schemas
	data, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if check {
		existing, err := os.ReadFile(output)
		if err != nil {
			return err
		}
		if !bytes.Equal(bytes.ReplaceAll(existing, []byte("\r\n"), []byte("\n")), data) {
			return fmt.Errorf("generated Swagger is stale; run go generate ./internal/interface/api/rest/routes/docs")
		}
		return nil
	}
	return os.WriteFile(output, data, 0644)
}

func collect(root string) (map[string]map[string]object, map[string]json.RawMessage, error) {
	files := token.NewFileSet()
	dirs := map[string][]*ast.File{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(files, path, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err == nil {
			dir := filepath.Dir(path)
			dirs[dir] = append(dirs[dir], file)
		}
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	paths := map[string]map[string]object{}
	schemas := map[string]json.RawMessage{}
	ids := map[string]bool{}
	for _, set := range dirs {
		types := localStructs(set)
		for _, file := range set {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Doc == nil {
					continue
				}
				ops, err := readAnnotations(fn.Doc, types, schemas)
				if err != nil {
					return nil, nil, fmt.Errorf("%s: %w", files.Position(fn.Pos()), err)
				}
				for _, op := range ops {
					id := op.value["operationId"].(string)
					if ids[id] {
						return nil, nil, fmt.Errorf("duplicate OpenAPI operation ID: %s", id)
					}
					ids[id] = true
					if paths[op.path] == nil {
						paths[op.path] = map[string]object{}
					}
					if paths[op.path][op.method] != nil {
						return nil, nil, fmt.Errorf("duplicate OpenAPI operation: %s %s", op.method, op.path)
					}
					paths[op.path][op.method] = op.value
				}
			}
		}
	}
	if len(paths) == 0 {
		return nil, nil, fmt.Errorf("no annotated OpenAPI routes found")
	}
	return paths, schemas, nil
}
