package processor

import (
	"bytes"
	"fmt"
	"go/token"
	"strings"
	"unicode"

	"github.com/dave/jennifer/jen"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

// GetQueryParams generates model-package structs for operations with query parameters.
func GetQueryParams(doc v3.Document) (map[string]string, error) {
	result := make(map[string]string)
	if doc.Paths == nil || doc.Paths.PathItems == nil {
		return result, nil
	}

	for path, item := range doc.Paths.PathItems.FromOldest() {
		if item == nil {
			return nil, fmt.Errorf("path %q: missing path item", path)
		}
		operations := item.GetOperations()
		if operations == nil {
			continue
		}
		for method, operation := range operations.FromOldest() {
			if operation == nil {
				continue
			}
			context := fmt.Sprintf("%s %s", strings.ToUpper(method), path)
			parameters, err := effectiveQueryParameters(doc, item.Parameters, operation.Parameters)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", context, err)
			}
			if len(parameters) == 0 {
				continue
			}
			name, err := exportedIdentifier(operation.OperationId)
			if err != nil {
				return nil, fmt.Errorf("%s: invalid operationId %q: %w", context, operation.OperationId, err)
			}
			name += "QueryParams"
			if _, exists := result[name]; exists {
				return nil, fmt.Errorf("%s: query struct name %q collides with another operation", context, name)
			}
			if doc.Components != nil && doc.Components.Schemas != nil {
				if _, exists := doc.Components.Schemas.Get(name); exists {
					return nil, fmt.Errorf("%s: query struct name %q collides with a component schema", context, name)
				}
			}
			source, err := createQueryModel(doc, name, parameters)
			if err != nil {
				return nil, fmt.Errorf("%s (operationId %q): %w", context, operation.OperationId, err)
			}
			result[name] = source
		}
	}
	return result, nil
}

func effectiveQueryParameters(doc v3.Document, pathParams, operationParams []*v3.Parameter) ([]*v3.Parameter, error) {
	type key struct{ name, in string }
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
			if k.name == "" || k.in == "" {
				return nil, fmt.Errorf("parameter must have a name and location")
			}
			if seen[k] {
				return nil, fmt.Errorf("duplicate %s parameter %q", k.in, k.name)
			}
			seen[k] = true
			if index, exists := positions[k]; exists && level == 1 {
				combined[index] = resolved
			} else {
				positions[k] = len(combined)
				combined = append(combined, resolved)
			}
		}
	}
	var result []*v3.Parameter
	for _, param := range combined {
		if param.In == "query" {
			result = append(result, param)
		}
	}
	return result, nil
}

func resolveParameter(doc v3.Document, param *v3.Parameter) (*v3.Parameter, error) {
	seen := make(map[string]bool)
	for param != nil {
		// libopenapi normally resolves references while retaining their reference metadata.
		if param.Name != "" && param.In != "" {
			return param, nil
		}
		if !param.IsReference() {
			break
		}
		ref := param.GetReference()
		const prefix = "#/components/parameters/"
		if !strings.HasPrefix(ref, prefix) || seen[ref] || doc.Components == nil || doc.Components.Parameters == nil {
			return nil, fmt.Errorf("unsupported or unresolved parameter reference %q", ref)
		}
		seen[ref] = true
		name := decodeReferenceName(strings.TrimPrefix(ref, prefix))
		var ok bool
		param, ok = doc.Components.Parameters.Get(name)
		if !ok {
			return nil, fmt.Errorf("unresolved parameter reference %q", ref)
		}
	}
	return nil, fmt.Errorf("missing or invalid parameter")
}

func createQueryModel(doc v3.Document, name string, params []*v3.Parameter) (string, error) {
	type field struct {
		name string
		typ  *jen.Statement
	}
	fields := make([]field, 0, len(params))
	used := make(map[string]string)
	for _, param := range params {
		fieldName, err := exportedIdentifier(param.Name)
		if err != nil {
			return "", fmt.Errorf("query parameter %q: %w", param.Name, err)
		}
		if previous, exists := used[fieldName]; exists {
			return "", fmt.Errorf("query parameters %q and %q produce the same field %q", previous, param.Name, fieldName)
		}
		used[fieldName] = param.Name
		typ, _, err := querySchemaType(doc, param.Schema)
		if err != nil {
			return "", fmt.Errorf("query parameter %q: %w", param.Name, err)
		}
		fields = append(fields, field{name: fieldName, typ: typ})
	}
	file := jen.NewFile("model")
	file.Type().Id(name).StructFunc(func(group *jen.Group) {
		for _, field := range fields {
			group.Id(field.name).Op("*").Add(field.typ)
		}
	})
	var output bytes.Buffer
	if err := file.Render(&output); err != nil {
		return "", fmt.Errorf("render query struct %q: %w", name, err)
	}
	return output.String(), nil
}

func querySchemaType(doc v3.Document, proxy *base.SchemaProxy) (*jen.Statement, bool, error) {
	if proxy == nil {
		return nil, false, fmt.Errorf("missing schema")
	}
	if proxy.IsTransformedRefWithSiblings() {
		low := proxy.GoLow()
		if low == nil || !onlyNullableSibling(low.GetTransformedRefSiblingSchema()) {
			return nil, false, fmt.Errorf("unsupported reference with schema siblings")
		}
		return queryReferenceType(doc, low.GetTransformedRefReference(), true)
	}
	if proxy.IsReference() {
		nullable := false
		if schema := proxy.Schema(); schema != nil && schema.Nullable != nil {
			nullable = *schema.Nullable
		}
		return queryReferenceType(doc, proxy.GetReference(), nullable)
	}
	schema := proxy.Schema()
	if schema == nil {
		return nil, false, fmt.Errorf("unresolved schema")
	}
	if schema.BooleanSchema != nil || len(schema.AllOf) != 0 || len(schema.AnyOf) != 0 || len(schema.OneOf) != 0 || schema.Not != nil {
		return nil, false, fmt.Errorf("unsupported composite or boolean schema")
	}
	nullable := schema.Nullable != nil && *schema.Nullable
	var schemaType string
	for _, typ := range schema.Type {
		if typ == "null" {
			nullable = true
		} else if schemaType != "" {
			return nil, false, fmt.Errorf("unsupported multiple schema types")
		} else {
			schemaType = typ
		}
	}
	switch schemaType {
	case "string":
		return jen.String(), nullable, nil
	case "integer":
		return jen.Int(), nullable, nil
	case "number":
		return jen.Float64(), nullable, nil
	case "boolean":
		return jen.Bool(), nullable, nil
	case "array":
		if schema.Items == nil || !schema.Items.IsA() {
			return nil, false, fmt.Errorf("array schema requires supported items")
		}
		item, itemNullable, err := querySchemaType(doc, schema.Items.A)
		if err != nil {
			return nil, false, fmt.Errorf("array items: %w", err)
		}
		if itemNullable {
			item = jen.Op("*").Add(item)
		}
		return jen.Index().Add(item), nullable, nil
	default:
		return nil, false, fmt.Errorf("unsupported schema type %q", schemaType)
	}
}

func onlyNullableSibling(node *yaml.Node) bool {
	if node == nil || node.Kind != yaml.MappingNode || len(node.Content) != 2 {
		return false
	}
	return node.Content[0].Value == "nullable" && node.Content[1].Value == "true"
}

func queryReferenceType(doc v3.Document, ref string, nullable bool) (*jen.Statement, bool, error) {
	const prefix = "#/components/schemas/"
	if !strings.HasPrefix(ref, prefix) || doc.Components == nil || doc.Components.Schemas == nil {
		return nil, false, fmt.Errorf("unsupported or unresolved schema reference %q", ref)
	}
	name := decodeReferenceName(strings.TrimPrefix(ref, prefix))
	schema, exists := doc.Components.Schemas.Get(name)
	if !exists || schema == nil || schema.Schema() == nil || !token.IsIdentifier(name) || name == "_" {
		return nil, false, fmt.Errorf("unresolved or invalid schema reference %q", ref)
	}
	return jen.Id(name), nullable, nil
}

func decodeReferenceName(name string) string {
	return strings.ReplaceAll(strings.ReplaceAll(name, "~1", "/"), "~0", "~")
}

func exportedIdentifier(value string) (string, error) {
	var result strings.Builder
	upper := true
	for _, r := range value {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			upper = true
			continue
		}
		if upper {
			r = unicode.ToUpper(r)
			upper = false
		}
		if result.Len() == 0 && !unicode.IsUpper(r) {
			result.WriteByte('X')
		}
		result.WriteRune(r)
	}
	name := result.String()
	if name == "" || !token.IsIdentifier(name) {
		return "", fmt.Errorf("cannot form a Go identifier")
	}
	return name, nil
}
