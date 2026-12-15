package processor

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dave/jennifer/jen"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/pb33f/libopenapi/orderedmap"
)

const (
	controllerContextPackage = "github.com/dezzles-apps/go-common/model"
	controllerErrorPackage   = "github.com/dezzles-apps/go-common/model/api"
)

var controllerPathParameter = regexp.MustCompile(`\{([^{}]+)\}`)

type controllerMethod struct {
	name          string
	operationID   string
	parameters    []jen.Code
	response      string
	verb          string
	path          string
	inputs        []*v3.Parameter
	bodyType      string
	bodyRequired  bool
	successStatus int
}

type controllerInterface struct {
	tag     string
	methods []controllerMethod
	names   map[string]bool
}

// GetControllerInterfaces generates interface source keyed by interface name.
// modelImportPath identifies the package containing component and query models.
func GetControllerInterfaces(doc v3.Document, modelImportPath string) (map[string]string, error) {
	interfaces, err := collectControllers(doc, modelImportPath)
	if err != nil {
		return nil, err
	}
	result := make(map[string]string)
	for name, controller := range interfaces {
		file := jen.NewFile("interfaces")
		file.ImportAlias(controllerContextPackage, "cmodel")
		file.ImportName(controllerErrorPackage, "api")
		if path.Base(modelImportPath) == "model" {
			file.ImportName(modelImportPath, "model")
		} else {
			file.ImportAlias(modelImportPath, "model")
		}
		file.Type().Id(name).InterfaceFunc(func(group *jen.Group) {
			for _, method := range controller.methods {
				method := method
				group.Id(method.name).Params(method.parameters...).ParamsFunc(func(results *jen.Group) {
					results.Id("statusCode").Op("*").Int()
					if method.response != "" {
						results.Id("response").Op("*").Qual(modelImportPath, method.response)
					}
					results.Id("errors").Qual(controllerErrorPackage, "Error")
				})
			}
		})
		var output bytes.Buffer
		if err := file.Render(&output); err != nil {
			return nil, fmt.Errorf("render controller %q: %w", name, err)
		}
		result[name] = output.String()
	}
	return result, nil
}

func collectControllers(doc v3.Document, modelImportPath string) (map[string]*controllerInterface, error) {
	if modelImportPath == "" || strings.TrimSpace(modelImportPath) != modelImportPath ||
		strings.ContainsAny(modelImportPath, " \t\r\n\"") ||
		modelImportPath == controllerContextPackage || modelImportPath == controllerErrorPackage {
		return nil, fmt.Errorf("invalid model import path %q", modelImportPath)
	}

	interfaces := make(map[string]*controllerInterface)
	if doc.Paths == nil || doc.Paths.PathItems == nil {
		return interfaces, nil
	}
	queryModels, err := GetQueryParams(doc)
	if err != nil {
		return nil, err
	}
	for path, item := range doc.Paths.PathItems.FromOldest() {
		if item == nil {
			return nil, fmt.Errorf("path %q: missing path item", path)
		}
		operations := item.GetOperations()
		if operations == nil {
			continue
		}
		for verb, operation := range operations.FromOldest() {
			context := fmt.Sprintf("%s %s", strings.ToUpper(verb), path)
			if operation == nil {
				return nil, fmt.Errorf("%s: missing operation", context)
			}
			if len(operation.Tags) == 0 || strings.TrimSpace(operation.Tags[0]) == "" {
				return nil, fmt.Errorf("%s: missing first tag", context)
			}
			interfaceName, err := exportedIdentifier(operation.Tags[0])
			if err != nil {
				return nil, fmt.Errorf("%s: invalid tag %q: %w", context, operation.Tags[0], err)
			}
			interfaceName += "Controller"
			controller := interfaces[interfaceName]
			if controller == nil {
				controller = &controllerInterface{tag: operation.Tags[0], names: make(map[string]bool)}
				interfaces[interfaceName] = controller
			} else if controller.tag != operation.Tags[0] {
				return nil, fmt.Errorf("%s: tag %q collides with tag %q as %s", context, operation.Tags[0], controller.tag, interfaceName)
			}
			name, err := exportedIdentifier(operation.OperationId)
			if err != nil {
				return nil, fmt.Errorf("%s: invalid operationId %q: %w", context, operation.OperationId, err)
			}
			if controller.names[name] {
				return nil, fmt.Errorf("%s: method %q collides with another operation", context, name)
			}
			method, err := buildControllerMethod(doc, path, item, operation, name, modelImportPath, queryModels)
			if err != nil {
				return nil, fmt.Errorf("%s (operationId %q): %w", context, operation.OperationId, err)
			}
			method.verb = strings.ToUpper(verb)
			method.path = path
			method.operationID = operation.OperationId
			controller.names[name] = true
			controller.methods = append(controller.methods, method)
		}
	}

	return interfaces, nil
}

func buildControllerMethod(doc v3.Document, path string, item *v3.PathItem, operation *v3.Operation, name, modelImportPath string, queryModels map[string]string) (controllerMethod, error) {
	method := controllerMethod{name: name, parameters: []jen.Code{
		jen.Id("ctx").Op("*").Qual(controllerContextPackage, "DAContext"),
	}}
	params, err := controllerParameters(doc, item.Parameters, operation.Parameters)
	if err != nil {
		return method, err
	}
	method.inputs = params
	method.response, err = controllerSuccessResponse(doc, operation.Responses)
	if err != nil {
		return method, err
	}
	for code := range operation.Responses.Codes.FromOldest() {
		n, parseErr := strconv.Atoi(code)
		if code == "2XX" {
			method.successStatus = 200
		} else if parseErr == nil && len(code) == 3 && n >= 200 && n < 300 {
			method.successStatus = n
		}
	}
	hasQuery := false
	for _, param := range params {
		hasQuery = hasQuery || param.In == "query"
	}
	used := map[string]bool{"ctx": true, "statusCode": true, "errors": true}
	if method.response != "" {
		used["response"] = true
	}
	if operation.RequestBody != nil {
		used["requestBody"] = true
	}
	if hasQuery {
		used["queryParams"] = true
	}
	pathParams := make(map[string]bool)
	for _, param := range params {
		switch param.In {
		case "query":
		case "path":
			if param.Required == nil || !*param.Required {
				return method, fmt.Errorf("path parameter %q must be required", param.Name)
			}
			if !strings.Contains(path, "{"+param.Name+"}") {
				return method, fmt.Errorf("path parameter %q is not present in the path", param.Name)
			}
			paramName, err := controllerParameterName(param.Name)
			if err != nil || used[paramName] {
				return method, fmt.Errorf("path parameter %q has an invalid or colliding Go name", param.Name)
			}
			typ, err := controllerPathType(param.Schema)
			if err != nil {
				return method, fmt.Errorf("path parameter %q: %w", param.Name, err)
			}
			used[paramName] = true
			pathParams[param.Name] = true
			method.parameters = append(method.parameters, jen.Id(paramName).Add(typ))
		default:
			return method, fmt.Errorf("unsupported %q parameter %q", param.In, param.Name)
		}
	}
	for _, match := range controllerPathParameter.FindAllStringSubmatch(path, -1) {
		if !pathParams[match[1]] {
			return method, fmt.Errorf("path placeholder %q has no path parameter", match[1])
		}
	}
	if operation.RequestBody != nil {
		body, err := resolveControllerRequestBody(doc, operation.RequestBody)
		if err != nil {
			return method, err
		}
		bodyType, err := controllerJSONModel(doc, body.Content)
		if err != nil {
			return method, fmt.Errorf("request body: %w", err)
		}
		method.bodyType = bodyType
		method.bodyRequired = body.Required != nil && *body.Required
		parameter := jen.Id("requestBody")
		if body.Required == nil || !*body.Required {
			parameter.Op("*")
		}
		method.parameters = append(method.parameters, parameter.Qual(modelImportPath, bodyType))
	}
	if hasQuery {
		queryName := name + "QueryParams"
		if _, ok := queryModels[queryName]; !ok {
			return method, fmt.Errorf("missing query model %q", queryName)
		}
		method.parameters = append(method.parameters, jen.Id("queryParams").Op("*").Qual(modelImportPath, queryName))
	}
	return method, nil
}

func controllerParameters(doc v3.Document, pathParams, operationParams []*v3.Parameter) ([]*v3.Parameter, error) {
	type key struct{ name, location string }
	var combined []*v3.Parameter
	positions := make(map[key]int)
	for level, params := range [][]*v3.Parameter{pathParams, operationParams} {
		seen := make(map[key]bool)
		for _, param := range params {
			resolved, err := resolveParameter(doc, param)
			if err != nil {
				return nil, err
			}
			k := key{resolved.Name, resolved.In}
			if k.name == "" || k.location == "" {
				return nil, fmt.Errorf("parameter must have a name and location")
			}
			if seen[k] {
				return nil, fmt.Errorf("duplicate %s parameter %q", k.location, k.name)
			}
			seen[k] = true
			if position, ok := positions[k]; ok && level == 1 {
				combined[position] = resolved
			} else {
				positions[k] = len(combined)
				combined = append(combined, resolved)
			}
		}
	}
	return combined, nil
}

func controllerParameterName(name string) (string, error) {
	exported, err := exportedIdentifier(name)
	if err != nil {
		return "", err
	}
	first, size := utf8.DecodeRuneInString(exported)
	result := string(unicode.ToLower(first)) + exported[size:]
	if !token.IsIdentifier(result) || result == "_" {
		return "", fmt.Errorf("invalid identifier %q", result)
	}
	return result, nil
}

func controllerPathType(proxy *base.SchemaProxy) (*jen.Statement, error) {
	if proxy == nil || proxy.IsReference() || proxy.IsTransformedRefWithSiblings() {
		return nil, fmt.Errorf("unsupported or missing path parameter schema")
	}
	schema := proxy.Schema()
	if schema == nil || len(schema.Type) != 1 || schema.BooleanSchema != nil ||
		len(schema.AllOf) != 0 || len(schema.AnyOf) != 0 || len(schema.OneOf) != 0 ||
		schema.Not != nil || (schema.Nullable != nil && *schema.Nullable) {
		return nil, fmt.Errorf("unsupported path parameter schema")
	}
	switch schema.Type[0] {
	case "string":
		return jen.String(), nil
	case "integer":
		return jen.Int(), nil
	case "number":
		return jen.Float64(), nil
	case "boolean":
		return jen.Bool(), nil
	default:
		return nil, fmt.Errorf("unsupported path parameter type %q", schema.Type[0])
	}
}

func resolveControllerRequestBody(doc v3.Document, body *v3.RequestBody) (*v3.RequestBody, error) {
	seen := make(map[string]bool)
	for body != nil && body.IsReference() {
		ref := body.GetReference()
		const prefix = "#/components/requestBodies/"
		if !strings.HasPrefix(ref, prefix) || seen[ref] || doc.Components == nil || doc.Components.RequestBodies == nil {
			return nil, fmt.Errorf("unsupported or unresolved request body reference %q", ref)
		}
		seen[ref] = true
		body, _ = doc.Components.RequestBodies.Get(decodeReferenceName(strings.TrimPrefix(ref, prefix)))
	}
	if body == nil {
		return nil, fmt.Errorf("unresolved request body")
	}
	return body, nil
}

func resolveControllerResponse(doc v3.Document, response *v3.Response) (*v3.Response, error) {
	seen := make(map[string]bool)
	for response != nil && response.IsReference() {
		ref := response.GetReference()
		const prefix = "#/components/responses/"
		if !strings.HasPrefix(ref, prefix) || seen[ref] || doc.Components == nil || doc.Components.Responses == nil {
			return nil, fmt.Errorf("unsupported or unresolved response reference %q", ref)
		}
		seen[ref] = true
		response, _ = doc.Components.Responses.Get(decodeReferenceName(strings.TrimPrefix(ref, prefix)))
	}
	if response == nil {
		return nil, fmt.Errorf("unresolved response")
	}
	return response, nil
}

func controllerJSONModel(doc v3.Document, content *orderedmap.Map[string, *v3.MediaType]) (string, error) {
	if content == nil || content.Len() != 1 {
		return "", fmt.Errorf("expected exactly one application/json content type")
	}
	media, ok := content.Get("application/json")
	if !ok || media == nil || media.Schema == nil || !media.Schema.IsReference() || media.Schema.IsTransformedRefWithSiblings() {
		return "", fmt.Errorf("expected application/json with a component schema reference")
	}
	ref := media.Schema.GetReference()
	const prefix = "#/components/schemas/"
	if !strings.HasPrefix(ref, prefix) || doc.Components == nil || doc.Components.Schemas == nil {
		return "", fmt.Errorf("unsupported or unresolved schema reference %q", ref)
	}
	name := decodeReferenceName(strings.TrimPrefix(ref, prefix))
	schema, ok := doc.Components.Schemas.Get(name)
	if !ok || schema == nil || schema.Schema() == nil || !token.IsIdentifier(name) || !ast.IsExported(name) {
		return "", fmt.Errorf("unresolved or invalid schema reference %q", ref)
	}
	return name, nil
}

func controllerSuccessResponse(doc v3.Document, responses *v3.Responses) (string, error) {
	if responses == nil || responses.Codes == nil {
		return "", fmt.Errorf("missing success response")
	}
	var success *v3.Response
	count := 0
	for code, response := range responses.Codes.FromOldest() {
		n, err := strconv.Atoi(code)
		if code == "2XX" || (err == nil && len(code) == 3 && n >= 200 && n < 300) {
			count++
			success = response
		}
	}
	if count != 1 {
		return "", fmt.Errorf("expected exactly one success response, found %d", count)
	}
	response, err := resolveControllerResponse(doc, success)
	if err != nil {
		return "", err
	}
	if response.Content == nil || response.Content.Len() == 0 {
		return "", nil
	}
	name, err := controllerJSONModel(doc, response.Content)
	if err != nil {
		return "", fmt.Errorf("success response: %w", err)
	}
	return name, nil
}
