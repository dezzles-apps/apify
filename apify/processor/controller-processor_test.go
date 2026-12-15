package processor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

const controllerFixtureModel = "github.com/dezzles-apps/apify/processor/expected/model"

func TestControllerInterfacesRibbonQuest(t *testing.T) {
	data, err := os.ReadFile("test/ribbon-quest.yml")
	if err != nil {
		t.Fatal(err)
	}
	doc := parseQueryDocument(t, string(data))
	interfaces, err := GetControllerInterfaces(doc, controllerFixtureModel)
	if err != nil {
		t.Fatal(err)
	}
	fixtures, err := filepath.Glob("expected/interfaces/*.golden")
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtures) != len(interfaces) {
		t.Errorf("got %d interfaces; want %d fixtures", len(interfaces), len(fixtures))
	}
	for _, path := range fixtures {
		name := strings.TrimSuffix(filepath.Base(path), ".golden")
		expected, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		actual, ok := interfaces[name]
		if !ok {
			t.Errorf("missing interface %q", name)
		} else if actual != string(expected) {
			t.Errorf("interface %q differs from %s\n got:\n%s\nwant:\n%s", name, path, actual, expected)
		}
	}
	typeCheckControllerFixtures(t, doc, interfaces)
}

func typeCheckControllerFixtures(t *testing.T, doc v3.Document, interfaces map[string]string) {
	t.Helper()
	dir := t.TempDir()
	write := func(path string, data []byte) {
		t.Helper()
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile(filepath.Join("..", name))
		if err != nil {
			t.Fatal(err)
		}
		write(name, data)
	}
	models, err := GetModels(doc)
	if err != nil {
		t.Fatal(err)
	}
	queryModels, err := GetQueryParams(doc)
	if err != nil {
		t.Fatal(err)
	}
	for name, source := range models {
		write(filepath.Join("processor", "expected", "model", name+".go"), []byte(source))
	}
	for name, source := range queryModels {
		write(filepath.Join("processor", "expected", "model", name+".go"), []byte(source))
	}
	for name, source := range interfaces {
		write(filepath.Join("processor", "expected", "interfaces", name+".go"), []byte(source))
	}
	cmd := exec.Command("go", "test", "./processor/expected/interfaces")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated interfaces do not type-check: %v\n%s", err, output)
	}
}

func TestControllerInterfacesReferencesAndParameters(t *testing.T) {
	const spec = `openapi: 3.0.3
info: {title: Test, version: "1"}
components:
  schemas:
    Input: {type: object}
    Output: {type: object}
  requestBodies:
    InputBody:
      content:
        application/json:
          schema: {$ref: '#/components/schemas/Input'}
  responses:
    OutputResponse:
      description: OK
      content:
        application/json:
          schema: {$ref: '#/components/schemas/Output'}
paths:
  /items/{item-id}:
    parameters:
      - {name: item-id, in: path, required: true, schema: {type: string}}
      - {name: filter, in: query, schema: {type: string}}
    get:
      tags: [Items, Ignored]
      operationId: findItems
      parameters:
        - {name: item-id, in: path, required: true, schema: {type: integer}}
        - {name: filter, in: query, schema: {type: boolean}}
      requestBody: {$ref: '#/components/requestBodies/InputBody'}
      responses:
        '200': {$ref: '#/components/responses/OutputResponse'}
  /items:
    post:
      tags: [Items]
      operationId: clearItems
      responses:
        '204': {description: No content}
`
	doc := parseQueryDocument(t, spec)
	result, err := GetControllerInterfaces(doc, "example.org/my/models")
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("expected one first-tag interface, got %v", result)
	}
	assertGeneratedGolden(t, result, "expected/controller-parameters/interfaces")
	queryModels, err := GetQueryParams(doc)
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedGolden(t, queryModels, "expected/controller-parameters/params")
}

func TestControllerInterfacesErrors(t *testing.T) {
	const base = `openapi: 3.0.3
info: {title: Test, version: "1"}
components:
  schemas:
    Output: {type: object}
paths:
  /x:
    get:
      %s
      responses:
        %s
`
	tests := []struct {
		name      string
		operation string
		responses string
		want      string
	}{
		{"missing tag", "operationId: find", "'200': {description: OK}", "missing first tag"},
		{"invalid tag", "tags: ['---']\n      operationId: find", "'200': {description: OK}", "invalid tag"},
		{"missing operation id", "tags: [Items]", "'200': {description: OK}", "invalid operationId"},
		{"multiple successes", "tags: [Items]\n      operationId: find", "'200': {description: OK}\n        '204': {description: No content}", "exactly one success response"},
		{"missing success", "tags: [Items]\n      operationId: find", "'400': {description: Bad}", "exactly one success response"},
		{"unsupported response", "tags: [Items]\n      operationId: find", "'200': {description: OK, content: {text/plain: {schema: {type: string}}}}", "application/json"},
		{"inline response", "tags: [Items]\n      operationId: find", "'200': {description: OK, content: {application/json: {schema: {type: string}}}}", "component schema reference"},
		{"invalid path parameter", "tags: [Items]\n      operationId: find\n      parameters:\n        - {name: id, in: path, required: true, schema: {type: string}}", "'200': {description: OK}", "not present in the path"},
		{"unsupported header", "tags: [Items]\n      operationId: find\n      parameters:\n        - {name: token, in: header, schema: {type: string}}", "'200': {description: OK}", "unsupported \"header\" parameter"},
		{"unsupported body", "tags: [Items]\n      operationId: find\n      requestBody: {content: {text/plain: {schema: {type: string}}}}", "'200': {description: OK}", "request body"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := parseQueryDocument(t, fmt.Sprintf(base, tt.operation, tt.responses))
			result, err := GetControllerInterfaces(doc, controllerFixtureModel)
			if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), "GET /x") || result != nil {
				t.Fatalf("got %v, %v; want contextual error containing %q and no partial result", result, err, tt.want)
			}
		})
	}
}

func TestControllerInterfacesPathValidation(t *testing.T) {
	const spec = `openapi: 3.0.3
info: {title: Test, version: "1"}
paths:
  /x/{%s}:
    get:
      tags: [Items]
      operationId: find
      %s
      responses: {'204': {description: OK}}
`
	tests := []struct{ name, parameter, want string }{
		{"id", "", "has no path parameter"},
		{"id", "parameters: [{name: id, in: path, schema: {type: string}}]", "must be required"},
		{"id", "parameters: [{name: id, in: path, required: true, schema: {type: array, items: {type: string}}}]", "unsupported path parameter type"},
		{"ctx", "parameters: [{name: ctx, in: path, required: true, schema: {type: string}}]", "colliding Go name"},
		{"type", "parameters: [{name: type, in: path, required: true, schema: {type: string}}]", "invalid or colliding Go name"},
	}
	for _, tt := range tests {
		t.Run(tt.name+" "+tt.want, func(t *testing.T) {
			_, err := GetControllerInterfaces(parseQueryDocument(t, fmt.Sprintf(spec, tt.name, tt.parameter)), controllerFixtureModel)
			if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), "GET /x/") {
				t.Fatalf("got %v; want contextual error containing %q", err, tt.want)
			}
		})
	}
}

func TestControllerInterfacesUnresolvedReferences(t *testing.T) {
	const spec = `openapi: 3.0.3
info: {title: Test, version: "1"}
paths:
  /x:
    get:
      tags: [Items]
      operationId: find
      responses: {'200': {description: OK}}
`
	doc := parseQueryDocument(t, spec)
	item, _ := doc.Paths.PathItems.Get("/x")
	item.Get.RequestBody = v3.CreateRequestBodyRef("#/components/requestBodies/Missing")
	if _, err := GetControllerInterfaces(doc, controllerFixtureModel); err == nil || !strings.Contains(err.Error(), "request body reference") {
		t.Fatalf("expected unresolved request body error, got %v", err)
	}
	item.Get.RequestBody = nil
	item.Get.Responses.Codes.Set("200", v3.CreateResponseRef("#/components/responses/Missing"))
	if _, err := GetControllerInterfaces(doc, controllerFixtureModel); err == nil || !strings.Contains(err.Error(), "response reference") {
		t.Fatalf("expected unresolved response error, got %v", err)
	}
}

func TestControllerInterfacesCollisions(t *testing.T) {
	const spec = `openapi: 3.0.3
info: {title: Test, version: "1"}
paths:
  /a:
    get:
      tags: [%s]
      operationId: find-items
      responses: {'204': {description: OK}}
  /b:
    get:
      tags: [%s]
      operationId: find_items
      responses: {'204': {description: OK}}
`
	for _, tt := range []struct{ first, second, want string }{
		{"Items", "Items", "method \"FindItems\" collides"},
		{"item-list", "item_list", "collides with tag"},
	} {
		_, err := GetControllerInterfaces(parseQueryDocument(t, fmt.Sprintf(spec, tt.first, tt.second)), controllerFixtureModel)
		if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), "GET /b") {
			t.Fatalf("got %v; want contextual error containing %q", err, tt.want)
		}
	}
}

func TestControllerInterfacesEmptyAndInvalidImport(t *testing.T) {
	result, err := GetControllerInterfaces(v3.Document{}, controllerFixtureModel)
	if err != nil || len(result) != 0 {
		t.Fatalf("got %v, %v; want empty result", result, err)
	}
	if _, err := GetControllerInterfaces(v3.Document{}, ""); err == nil {
		t.Fatal("expected invalid model import error")
	}
}
