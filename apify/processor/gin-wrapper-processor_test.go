package processor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

const ginFixtureSpec = `openapi: 3.0.3
info: {title: Test, version: "1"}
components:
  schemas:
    Input:
      type: object
      properties: {name: {type: string}}
    Output:
      type: object
      properties: {name: {type: string}}
paths:
  /items/{item-id}:
    parameters:
      - {name: item-id, in: path, required: true, schema: {type: string}}
      - {name: active, in: query, schema: {type: string}}
    get:
      tags: [Items]
      operationId: find
      parameters:
        - {name: item-id, in: path, required: true, schema: {type: integer}}
        - {name: active, in: query, required: true, schema: {type: boolean}}
        - {name: ids, in: query, schema: {type: array, items: {type: integer}}}
        - {name: term, in: query, schema: {type: string}}
        - {name: price, in: query, schema: {type: number}}
      requestBody:
        content: {application/json: {schema: {$ref: '#/components/schemas/Input'}}}
      responses:
        '201':
          description: OK
          content: {application/json: {schema: {$ref: '#/components/schemas/Output'}}}
  /items:
    post:
      tags: [Items]
      operationId: create
      requestBody:
        required: true
        content: {application/json: {schema: {$ref: '#/components/schemas/Input'}}}
      responses: {'204': {description: OK}}
  /range:
    get:
      tags: [Items]
      operationId: range
      responses: {'2XX': {description: OK}}
`

func TestGinWrappersGeneratedHTTP(t *testing.T) {
	doc := parseQueryDocument(t, ginFixtureSpec)
	testGinGenerated(t, doc, ginHTTPTest, "expected/wrappers/http")
}

func TestGinWrappersRibbonQuest(t *testing.T) {
	data, err := os.ReadFile("test/ribbon-quest.yml")
	if err != nil {
		t.Fatal(err)
	}
	testGinGenerated(t, parseQueryDocument(t, string(data)), "", "expected/wrappers/ribbon-quest")
}

func TestGinWrappersMultipleTypedParameters(t *testing.T) {
	const spec = `openapi: 3.0.3
info: {title: Test, version: "1"}
paths:
  /test/{id}/{enabled}/{amount}/{name}:
    get:
      tags: [Values]
      operationId: find
      parameters:
        - {name: id, in: path, required: true, schema: {type: integer}}
        - {name: enabled, in: path, required: true, schema: {type: boolean}}
        - {name: amount, in: path, required: true, schema: {type: number}}
        - {name: name, in: path, required: true, schema: {type: string}}
        - {name: flags, in: query, schema: {type: array, items: {type: boolean}}}
        - {name: prices, in: query, schema: {type: array, items: {type: number}}}
        - {name: names, in: query, schema: {type: array, items: {type: string}}}
      responses: {'200': {description: OK}}
`
	testGinGenerated(t, parseQueryDocument(t, spec), ginTypedHTTPTest, "expected/wrappers/typed")
}

const ginTypedHTTPTest = `package wrappers
import (
	"net/http/httptest"
	"testing"
	"github.com/gin-gonic/gin"
	"github.com/dezzles-apps/apify/processor/expected/model"
	cmodel "github.com/dezzles-apps/go-common/model"
	"github.com/dezzles-apps/go-common/model/api"
)
type valuesController struct { called bool }
func (v *valuesController) Find(ctx *cmodel.DAContext, id int, enabled bool, amount float64, name string, q *model.FindQueryParams) (*int, api.Error) {
	v.called = id == 12 && enabled && amount == 1.5 && name == "hello" &&
		q.Flags != nil && len(*q.Flags) == 2 && (*q.Flags)[0] && !(*q.Flags)[1] &&
		q.Prices != nil && len(*q.Prices) == 1 && (*q.Prices)[0] == 2.5 &&
		q.Names != nil && len(*q.Names) == 2 && (*q.Names)[1] == "b"
	return nil, nil
}
func TestTypedParameters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	v := &valuesController{}
	NewValuesControllerGinWrapper(v, e)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest("GET", "/test/12/true/1.5/hello?flags=true&flags=false&prices=2.5&names=a&names=b", nil))
	if w.Code != 200 || !v.called { t.Fatalf("status=%d called=%v body=%s", w.Code, v.called, w.Body.String()) }
	for _, path := range []string{"/test/12/TRUE/1.5/hello", "/test/12/true/Inf/hello"} {
		v.called = false
		w = httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 400 || v.called { t.Fatalf("path %s status=%d called=%v", path, w.Code, v.called) }
	}
}
`

func testGinGenerated(t *testing.T, doc v3.Document, httpTest, goldenDir string) {
	t.Helper()
	wrappers, err := GetGinControllerWrappers(doc, controllerFixtureModel, "github.com/dezzles-apps/apify/processor/expected/interfaces")
	if err != nil {
		t.Fatal(err)
	}
	if len(wrappers) == 0 {
		t.Fatal("no wrappers generated")
	}
	assertGeneratedGolden(t, wrappers, goldenDir)
	dir := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		path := filepath.Join(dir, name)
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
	queries, err := GetQueryParams(doc)
	if err != nil {
		t.Fatal(err)
	}
	interfaces, err := GetControllerInterfaces(doc, controllerFixtureModel)
	if err != nil {
		t.Fatal(err)
	}
	for name, source := range models {
		write("processor/expected/model/"+name+".go", []byte(source))
	}
	for name, source := range queries {
		write("processor/expected/model/"+name+".go", []byte(source))
	}
	for name, source := range interfaces {
		write("processor/expected/interfaces/"+name+".go", []byte(source))
	}
	for name, source := range wrappers {
		write("processor/expected/wrappers/"+name+".go", []byte(source))
	}
	names := make([]string, 0, len(wrappers))
	for name := range wrappers {
		names = append(names, name)
	}
	sort.Strings(names)
	var registration strings.Builder
	registration.WriteString("package wrappers\nimport (\"testing\"; \"github.com/gin-gonic/gin\")\nfunc TestAllRoutesRegister(t *testing.T) { gin.SetMode(gin.TestMode); engine := gin.New()\n")
	for _, name := range names {
		fmt.Fprintf(&registration, "New%sGinWrapper(nil, engine)\n", name)
	}
	registration.WriteString("}\n")
	write("processor/expected/wrappers/routes_test.go", []byte(registration.String()))
	if httpTest != "" {
		write("processor/expected/wrappers/http_test.go", []byte(httpTest))
	}
	if goldenDir == "expected/wrappers/http" {
		for _, name := range []string{"success", "nil", "error"} {
			data, err := os.ReadFile(filepath.Join("expected", "wrappers", "http-responses", name+".golden"))
			if err != nil {
				t.Fatal(err)
			}
			write("processor/expected/wrappers/testdata/"+name+".golden", data)
		}
	}
	cmd := exec.Command("go", "test", "./processor/expected/wrappers", "-count=1")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated wrapper tests failed: %v\n%s\nGenerated wrappers:\n%v", err, output, wrappers)
	}
}

const ginHTTPTest = `package wrappers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dezzles-apps/apify/processor/expected/model"
	cmodel "github.com/dezzles-apps/go-common/model"
	"github.com/dezzles-apps/go-common/model/api"
	"github.com/gin-gonic/gin"
)

type failure struct { Message string ` + "`json:\"message\"`" + `; code int }
func (e *failure) StatusCode() int { return e.code }
func (e *failure) Errors() []api.Error { return nil }
func (e *failure) Err() api.Error { return e }
func (e *failure) Fail() bool { return true }
func (e *failure) Error() string { return e.Message }

type controller struct {
	called int
	ctx *cmodel.DAContext
	id int
	body *model.Input
	query *model.FindQueryParams
	status *int
	response *model.Output
	err api.Error
}
func (m *controller) Find(ctx *cmodel.DAContext, id int, body *model.Input, query *model.FindQueryParams) (*int, *model.Output, api.Error) {
	m.called++; m.ctx = ctx; m.id = id; m.body = body; m.query = query
	return m.status, m.response, m.err
}
func (m *controller) Create(ctx *cmodel.DAContext, body model.Input) (*int, api.Error) {
	m.called++; m.ctx = ctx; m.body = &body
	return m.status, m.err
}
func (m *controller) Range(ctx *cmodel.DAContext) (*int, api.Error) {
	m.called++; m.ctx = ctx
	return m.status, m.err
}
func setup(m *controller) (*gin.Engine, *cmodel.DAContext) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	context := &cmodel.DAContext{}
	engine.Use(func(c *gin.Context) { c.Set(cmodel.DAContextKey, context); c.Next() })
	NewItemsControllerGinWrapper(m, engine)
	return engine, context
}
func request(e *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}
func assertBody(t *testing.T, w *httptest.ResponseRecorder, name string) {
	t.Helper()
	expected, err := os.ReadFile(filepath.Join("testdata", name+".golden"))
	if err != nil { t.Fatal(err) }
	if strings.TrimSpace(w.Body.String()) != strings.TrimSpace(string(expected)) {
		t.Fatalf("body mismatch: got %q; want %q", w.Body.String(), expected)
	}
}
func TestSuccessAndInputs(t *testing.T) {
	m := &controller{response: &model.Output{Name: "ok"}}
	e, expectedCtx := setup(m)
	w := request(e, "GET", "/items/42?active=true&ids=1&ids=2&term=&price=1.5", ` + "`{\"name\":\"body\"}`" + `)
	if w.Code != 201 || m.called != 1 || m.ctx != expectedCtx || m.id != 42 || m.body == nil || m.body.Name != "body" {
		t.Fatalf("bad request adaptation: %d %#v %s", w.Code, m, w.Body.String())
	}
	if m.query.Active == nil || !*m.query.Active || m.query.Ids == nil || len(*m.query.Ids) != 2 || (*m.query.Ids)[1] != 2 || m.query.Term == nil || *m.query.Term != "" || m.query.Price == nil || *m.query.Price != 1.5 {
		t.Fatalf("bad query: %#v", m.query)
	}
	assertBody(t, w, "success")
	m.called = 0
	w = request(e, "GET", "/items/4?active=false", "")
	if w.Code != 201 || m.called != 1 || m.body != nil || m.query.Ids != nil || m.query.Term != nil { t.Fatalf("optional values: %d %#v", w.Code, m) }
}
func TestInvalidRequests(t *testing.T) {
	cases := []struct{ method, path, body string }{
		{"GET", "/items/not-an-int?active=true", ""},
		{"GET", "/items/1", ""},
		{"GET", "/items/1?active=wrong", ""},
		{"GET", "/items/1?active=1", ""},
		{"GET", "/items/1?active=true&active=false", ""},
		{"GET", "/items/1?active=true&ids=bad", ""},
		{"GET", "/items/1?active=true&price=NaN", ""},
		{"GET", "/items/1?active=true", "{"},
		{"GET", "/items/1?active=true", "{} {}"},
		{"POST", "/items", ""},
		{"POST", "/items", "null"},
	}
	for _, tc := range cases {
		m := &controller{}
		e, _ := setup(m)
		w := request(e, tc.method, tc.path, tc.body)
		var payload struct { Errors []struct { Field, Message string } }
		if err := json.Unmarshal(w.Body.Bytes(), &payload); w.Code != 400 || m.called != 0 || err != nil || len(payload.Errors) != 1 || payload.Errors[0].Message == "" {
			t.Fatalf("%s %s: %d %s called=%d err=%v", tc.method, tc.path, w.Code, w.Body.String(), m.called, err)
		}
	}
}
func TestResponses(t *testing.T) {
	m := &controller{}
	e, _ := setup(m)
	w := request(e, "POST", "/items", ` + "`{\"name\":\"ok\"}`" + `)
	if w.Code != 204 || w.Body.Len() != 0 || m.called != 1 || m.body.Name != "ok" { t.Fatalf("204: %d %s", w.Code, w.Body.String()) }
	w = request(e, "GET", "/range", "")
	if w.Code != 200 || w.Body.Len() != 0 { t.Fatalf("range: %d %s", w.Code, w.Body.String()) }
	status := http.StatusAccepted
	m.status = &status
	w = request(e, "GET", "/items/1?active=true", "")
	if w.Code != 202 { t.Fatalf("nil response: %d %s", w.Code, w.Body.String()) }
	assertBody(t, w, "nil")
	m.err = &failure{Message: "failed", code: 409}
	w = request(e, "GET", "/items/1?active=true", "")
	if w.Code != 409 { t.Fatalf("controller error: %d %s", w.Code, w.Body.String()) }
	assertBody(t, w, "error")
	m.err = nil
	status = 9999
	w = request(e, "GET", "/items/1?active=true", "")
	if w.Code != 500 { t.Fatalf("invalid status: %d %s", w.Code, w.Body.String()) }
	m.err = &failure{Message: "failed", code: 0}
	w = request(e, "GET", "/items/1?active=true", "")
	if w.Code != 500 { t.Fatalf("invalid error status: %d %s", w.Code, w.Body.String()) }
	m.err = &failure{Message: "failed", code: 304}
	w = request(e, "GET", "/items/1?active=true", "")
	if w.Code != 304 || w.Body.Len() != 0 { t.Fatalf("body forbidden: %d %s", w.Code, w.Body.String()) }
	var nilFailure *failure
	m.err = nilFailure
	status = http.StatusAccepted
	w = request(e, "GET", "/items/1?active=true", "")
	if w.Code != 202 { t.Fatalf("typed nil error: %d %s", w.Code, w.Body.String()) }
}
`

func TestGinWrapperGenerationErrors(t *testing.T) {
	const base = `openapi: 3.0.3
info: {title: Test, version: "1"}
components:
  schemas:
    Filter: {type: object}
paths:
  /items:
    get:
      tags: [Items]
      operationId: list
      parameters:
        - name: filter
          in: query
          %s
      responses: {'200': {description: OK}}
`
	cases := []struct{ name, parameter string }{
		{"style", "style: spaceDelimited\n          schema: {type: array, items: {type: string}}"},
		{"explode", "explode: false\n          schema: {type: array, items: {type: string}}"},
		{"reference", "schema: {$ref: '#/components/schemas/Filter'}"},
		{"nested", "schema: {type: array, items: {type: array, items: {type: string}}}"},
		{"nullable items", "schema: {type: array, items: {type: string, nullable: true}}"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := parseQueryDocument(t, fmt.Sprintf(base, tc.parameter))
			result, err := GetGinControllerWrappers(doc, controllerFixtureModel, "example.org/interfaces")
			if err == nil || result != nil || !strings.Contains(err.Error(), "GET /items") || !strings.Contains(err.Error(), "filter") {
				t.Fatalf("got %v, %v", result, err)
			}
		})
	}
	if result, err := GetGinControllerWrappers(v3.Document{}, controllerFixtureModel, ""); err == nil || result != nil {
		t.Fatalf("expected invalid interface import error: %v %v", result, err)
	}
}

func TestGinRouteValidation(t *testing.T) {
	for _, path := range []string{"/x/{id}.json", "/x/{id}/{broken", "/x/:id", "/x/*path", "/x/{id}/{id}"} {
		if _, err := ginRoute(path); err == nil {
			t.Errorf("accepted unsupported route %q", path)
		}
	}
	root := &ginRouteNode{}
	if err := root.add("/items/:id/a"); err != nil {
		t.Fatal(err)
	}
	if err := root.add("/items/:name/b"); err == nil {
		t.Fatal("expected conflicting wildcard names")
	}
	if err := root.add("/items/:id/a"); err == nil {
		t.Fatal("expected duplicate route")
	}
}

func TestGinWrapperRejectsRouteConflicts(t *testing.T) {
	const spec = `openapi: 3.0.3
info: {title: Test, version: "1"}
paths:
  /items/{id}/first:
    get:
      tags: [First]
      operationId: find-first
      parameters: [{name: id, in: path, required: true, schema: {type: string}}]
      responses: {'200': {description: OK}}
  /items/{name}/second:
    get:
      tags: [Second]
      operationId: find-second
      parameters: [{name: name, in: path, required: true, schema: {type: string}}]
      responses: {'200': {description: OK}}
`
	result, err := GetGinControllerWrappers(parseQueryDocument(t, spec), controllerFixtureModel, "example.org/interfaces")
	if err == nil || result != nil || !strings.Contains(err.Error(), "route conflict") || !strings.Contains(err.Error(), "operationId") {
		t.Fatalf("got %v, %v", result, err)
	}
}
