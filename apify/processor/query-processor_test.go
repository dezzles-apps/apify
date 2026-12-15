package processor

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

func parseQueryDocument(t *testing.T, data string) v3.Document {
	t.Helper()
	document, err := libopenapi.NewDocument([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	model, err := document.BuildV3Model()
	if err != nil {
		t.Fatal(err)
	}
	return model.Model
}

func assertQueryModels(t *testing.T, actual map[string]string, names ...string) {
	t.Helper()
	if len(actual) != len(names) {
		t.Errorf("got %d query structs; want %d", len(actual), len(names))
	}
	for _, name := range names {
		expected, err := os.ReadFile(filepath.Join("expected", "params", name+".golden"))
		if err != nil {
			t.Errorf("cannot read expected query struct %q: %v", name, err)
			continue
		}
		source, ok := actual[name]
		if !ok {
			t.Errorf("missing query struct %q", name)
		} else if source != string(expected) {
			t.Errorf("query struct %q does not match expected content\n got: %q\nwant: %q", name, source, string(expected))
		}
	}
}

func TestQueryParamsRibbonQuest(t *testing.T) {
	data, err := os.ReadFile("test/ribbon-quest.yml")
	if err != nil {
		t.Fatal(err)
	}
	result, err := GetQueryParams(parseQueryDocument(t, string(data)))
	if err != nil {
		t.Fatal(err)
	}
	assertQueryModels(t, result, "GetShinyStatsQueryParams", "GetEventsQueryParams")
}

const querySpec = `openapi: 3.0.3
info: {title: Test, version: "1"}
components:
  schemas:
    Filter:
      type: object
      properties:
        value: {type: string}
  parameters:
    Shared:
      name: shared
      in: query
      schema: {type: string}
paths:
  /example:
    parameters:
      - $ref: '#/components/parameters/Shared'
      - name: path-only
        in: path
        required: true
        schema: {type: string}
      - name: overridden
        in: query
        schema: {type: string}
    get:
      operationId: find-items
      parameters:
        - name: overridden
          in: query
          required: true
          schema: {type: integer}
        - name: flag
          in: query
          required: true
          schema: {type: boolean}
        - name: min-price
          in: query
          schema: {type: number}
        - name: ids
          in: query
          schema:
            type: array
            items: {type: string}
        - name: filter
          in: query
          schema: {$ref: '#/components/schemas/Filter'}
      responses: {'200': {description: OK}}
    post:
      operationId: createItems
      responses: {'200': {description: OK}}
  /empty:
    get:
      responses: {'200': {description: OK}}
`

func TestQueryParamsInheritanceAndTypes(t *testing.T) {
	doc := parseQueryDocument(t, querySpec)
	result, err := GetQueryParams(doc)
	if err != nil {
		t.Fatal(err)
	}
	assertQueryModels(t, result, "FindItemsQueryParams", "CreateItemsQueryParams")

	// Type-check generated code together with the existing component models.
	models, err := GetModels(doc)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for name, source := range result {
		file, err := parser.ParseFile(fset, name+".go", source, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	file, err := parser.ParseFile(fset, "Filter.go", models["Filter"], 0)
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, file)
	if _, err := new(types.Config).Check("model", fset, files, nil); err != nil {
		t.Fatalf("generated models do not type-check: %v", err)
	}
}

func TestQueryParamsErrors(t *testing.T) {
	tests := []struct {
		name       string
		operation  string
		parameters string
		want       string
	}{
		{"missing operation id", "", "- {name: x, in: query, schema: {type: string}}", "invalid operationId"},
		{"unsupported object", "operationId: find", "- {name: x, in: query, schema: {type: object}}", "unsupported schema type"},
		{"missing schema", "operationId: find", "- {name: x, in: query}", "missing schema"},
		{"missing array items", "operationId: find", "- {name: x, in: query, schema: {type: array}}", "array schema requires"},
		{"composite schema", "operationId: find", "- {name: x, in: query, schema: {oneOf: [{type: string}, {type: integer}]}}", "unsupported composite"},
		{"field collision", "operationId: find", "- {name: user-id, in: query, schema: {type: string}}\n        - {name: user_id, in: query, schema: {type: string}}", "same field"},
		{"empty field", "operationId: find", "- {name: '---', in: query, schema: {type: string}}", "cannot form a Go identifier"},
		{"duplicate parameter", "operationId: find", "- {name: x, in: query, schema: {type: string}}\n        - {name: x, in: query, schema: {type: integer}}", "duplicate query parameter"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := fmt.Sprintf(`openapi: 3.0.3
info: {title: Test, version: "1"}
paths:
  /x:
    get:
      %s
      parameters:
        %s
      responses: {'200': {description: OK}}
`, tt.operation, tt.parameters)
			_, err := GetQueryParams(parseQueryDocument(t, spec))
			if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), "GET /x") {
				t.Fatalf("got error %v; want contextual error containing %q", err, tt.want)
			}
		})
	}
}

func TestQueryParamsNameCollisions(t *testing.T) {
	spec := `openapi: 3.0.3
info: {title: Test, version: "1"}
components:
  schemas:
    FindQueryParams: {type: object}
paths:
  /x:
    get:
      operationId: find
      parameters:
        - {name: x, in: query, schema: {type: string}}
      responses: {'200': {description: OK}}
`
	doc := parseQueryDocument(t, spec)
	if _, err := GetQueryParams(doc); err == nil || !strings.Contains(err.Error(), "collides with a component schema") {
		t.Fatalf("expected component collision, got %v", err)
	}
	doc.Components = nil
	item, _ := doc.Paths.PathItems.Get("/x")
	item.Post = item.Get
	if _, err := GetQueryParams(doc); err == nil || !strings.Contains(err.Error(), "collides with another operation") {
		t.Fatalf("expected operation collision, got %v", err)
	}
}

func TestQueryParamsUnresolvedReferences(t *testing.T) {
	doc := parseQueryDocument(t, querySpec)
	item, _ := doc.Paths.PathItems.Get("/example")
	original := item.Get.Parameters[0]
	item.Get.Parameters[0] = v3.CreateParameterRef("#/components/parameters/Missing")
	if _, err := GetQueryParams(doc); err == nil || !strings.Contains(err.Error(), "unresolved parameter reference") {
		t.Fatalf("expected unresolved parameter reference error, got %v", err)
	}
	item.Get.Parameters[0] = original
	item.Get.Parameters[0].Schema = base.CreateSchemaProxyRef("#/components/schemas/Missing")
	if _, err := GetQueryParams(doc); err == nil || !strings.Contains(err.Error(), "unresolved or invalid schema reference") {
		t.Fatalf("expected unresolved schema reference error, got %v", err)
	}
}

func TestQueryParamsNullableAndNames(t *testing.T) {
	spec := `openapi: 3.1.0
info: {title: Test, version: "1"}
components:
  schemas:
    Filter: {type: object}
paths:
  /x:
    get:
      operationId: find
      parameters:
        - name: 123-items
          in: query
          schema: {type: [string, "null"]}
        - name: nullable-ref
          in: query
          schema:
            $ref: '#/components/schemas/Filter'
            nullable: true
        - name: nullable-items
          in: query
          schema:
            type: array
            items: {type: [integer, "null"]}
      responses: {'200': {description: OK}}
`
	result, err := GetQueryParams(parseQueryDocument(t, spec))
	if err != nil {
		t.Fatal(err)
	}
	assertQueryModels(t, result, "FindQueryParams")

	unsupported := strings.Replace(spec, "nullable: true", "nullable: true\n            type: string", 1)
	if _, err := GetQueryParams(parseQueryDocument(t, unsupported)); err == nil || !strings.Contains(err.Error(), "unsupported reference with schema siblings") {
		t.Fatalf("expected unsupported reference siblings error, got %v", err)
	}
}

func TestQueryParamsNoPaths(t *testing.T) {
	result, err := GetQueryParams(v3.Document{})
	if err != nil || len(result) != 0 {
		t.Fatalf("got %v, %v; want empty result", result, err)
	}
}
