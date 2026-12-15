package processor

import (
	"fmt"
	"sort"
	"strings"

	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

// GetGinControllerWrappers generates a Gin wrapper for each controller interface.
// The import paths identify the packages containing the generated models and interfaces.
func GetGinControllerWrappers(doc v3.Document, modelImportPath, interfaceImportPath string) (map[string]string, error) {
	if interfaceImportPath == "" || strings.TrimSpace(interfaceImportPath) != interfaceImportPath ||
		strings.ContainsAny(interfaceImportPath, " \t\r\n\"") ||
		interfaceImportPath == modelImportPath || interfaceImportPath == controllerContextPackage ||
		interfaceImportPath == controllerErrorPackage || ginReservedImport(interfaceImportPath) {
		return nil, fmt.Errorf("invalid interface import path %q", interfaceImportPath)
	}
	if ginReservedImport(modelImportPath) {
		return nil, fmt.Errorf("invalid model import path %q", modelImportPath)
	}
	controllers, err := collectControllers(doc, modelImportPath)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(controllers))
	for name := range controllers {
		names = append(names, name)
	}
	sort.Strings(names)
	routes := make(map[string]*ginRouteNode)
	for _, name := range names {
		for _, method := range controllers[name].methods {
			context := fmt.Sprintf("%s %s (operationId %q)", method.verb, method.path, method.operationID)
			route, err := ginRoute(method.path)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", context, err)
			}
			root := routes[method.verb]
			if root == nil {
				root = &ginRouteNode{}
				routes[method.verb] = root
			}
			if err := root.add(route); err != nil {
				return nil, fmt.Errorf("%s: %w", context, err)
			}
			for _, input := range method.inputs {
				if input.In == "path" && (input.Style != "" && input.Style != "simple" || input.Explode != nil && *input.Explode) {
					return nil, fmt.Errorf("%s: path parameter %q: unsupported serialization", context, input.Name)
				}
				if input.In == "query" {
					if _, _, err := ginQueryType(input); err != nil {
						return nil, fmt.Errorf("%s: query parameter %q: %w", context, input.Name, err)
					}
				}
			}
		}
	}
	result := make(map[string]string, len(controllers))
	for _, name := range names {
		source, err := renderGinWrapper(name, controllers[name], modelImportPath, interfaceImportPath)
		if err != nil {
			return nil, fmt.Errorf("render Gin wrapper %q: %w", name, err)
		}
		result[name] = source
	}
	return result, nil
}

func ginReservedImport(importPath string) bool {
	switch importPath {
	case "github.com/gin-gonic/gin", "encoding/json", "fmt", "io", "math", "reflect", "strconv":
		return true
	default:
		return false
	}
}

type ginRouteNode struct {
	children map[string]*ginRouteNode
	wildcard string
	terminal bool
}

func (n *ginRouteNode) add(route string) error {
	for _, segment := range strings.Split(strings.TrimPrefix(route, "/"), "/") {
		key := segment
		if strings.HasPrefix(segment, ":") {
			if n.wildcard != "" && n.wildcard != segment {
				return fmt.Errorf("Gin route conflict: wildcard %q conflicts with %q", segment, n.wildcard)
			}
			n.wildcard = segment
			key = ":"
		}
		if n.children == nil {
			n.children = make(map[string]*ginRouteNode)
		}
		if n.children[key] == nil {
			n.children[key] = &ginRouteNode{}
		}
		n = n.children[key]
	}
	if n.terminal {
		return fmt.Errorf("Gin route conflict: duplicate route %q", route)
	}
	n.terminal = true
	return nil
}

func ginRoute(path string) (string, error) {
	if !strings.HasPrefix(path, "/") {
		return "", fmt.Errorf("unsupported Gin route %q", path)
	}
	segments := strings.Split(path, "/")
	seen := make(map[string]bool)
	for i, segment := range segments {
		if strings.ContainsAny(segment, ":*") {
			return "", fmt.Errorf("unsupported Gin route segment %q", segment)
		}
		if strings.ContainsAny(segment, "{}") {
			match := controllerPathParameter.FindStringSubmatch(segment)
			if len(match) != 2 || match[0] != segment || strings.ContainsAny(match[1], "/:*{}") {
				return "", fmt.Errorf("unsupported Gin route segment %q", segment)
			}
			if seen[match[1]] {
				return "", fmt.Errorf("duplicate Gin path parameter %q", match[1])
			}
			seen[match[1]] = true
			segments[i] = ":" + match[1]
		}
	}
	return strings.Join(segments, "/"), nil
}

func ginQueryType(param *v3.Parameter) (string, bool, error) {
	if param.Style != "" && param.Style != "form" || param.Explode != nil && !*param.Explode ||
		param.Content != nil && param.Content.Len() != 0 || param.AllowReserved {
		return "", false, fmt.Errorf("unsupported serialization")
	}
	proxy := param.Schema
	if proxy == nil || proxy.IsReference() || proxy.IsTransformedRefWithSiblings() {
		return "", false, fmt.Errorf("unsupported query schema reference")
	}
	schema := proxy.Schema()
	if schema == nil {
		return "", false, fmt.Errorf("missing query schema")
	}
	array := len(schema.Type) == 1 && schema.Type[0] == "array"
	if array {
		if schema.Items == nil || !schema.Items.IsA() {
			return "", false, fmt.Errorf("unsupported array items")
		}
		proxy = schema.Items.A
		if proxy == nil || proxy.IsReference() || proxy.IsTransformedRefWithSiblings() {
			return "", false, fmt.Errorf("unsupported array item reference")
		}
		schema = proxy.Schema()
		if schema == nil || schema.Nullable != nil && *schema.Nullable {
			return "", false, fmt.Errorf("unsupported nullable array item")
		}
	}
	if schema == nil || schema.BooleanSchema != nil || len(schema.AllOf) != 0 || len(schema.AnyOf) != 0 ||
		len(schema.OneOf) != 0 || schema.Not != nil {
		return "", false, fmt.Errorf("unsupported query schema")
	}
	var typ string
	for _, value := range schema.Type {
		if value == "null" && !array {
			continue
		}
		if typ != "" {
			return "", false, fmt.Errorf("unsupported query schema types")
		}
		typ = value
	}
	switch typ {
	case "string", "integer", "number", "boolean":
		return typ, array, nil
	default:
		return "", false, fmt.Errorf("unsupported query type %q", typ)
	}
}
