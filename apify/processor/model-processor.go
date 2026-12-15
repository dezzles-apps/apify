package processor

import (
	"bytes"
	"strings"

	"github.com/dave/jennifer/jen"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

func createModel(schemaName string, schema *base.SchemaProxy) (string, error) {
	file := jen.NewFile("model")
	model := jen.Type().Id(schemaName).StructFunc(func(fields *jen.Group) {
		if schema == nil || schema.Schema() == nil || schema.Schema().Properties == nil {
			return
		}

		for propertyName, property := range schema.Schema().Properties.FromOldest() {
			fields.Id(strings.ToUpper(propertyName[:1]) + propertyName[1:]).
				Add(propertyType(property)).
				Tag(map[string]string{"json": propertyName})
		}
	})
	file.Add(model)

	var output bytes.Buffer
	if err := file.Render(&output); err != nil {
		return "", err
	}
	return output.String(), nil
}

func propertyType(property *base.SchemaProxy) *jen.Statement {
	if property == nil {
		return jen.Interface()
	}
	if lowProperty := property.GoLow(); lowProperty != nil {
		if lowProperty.IsTransformedRefWithSiblings() {
			reference := lowProperty.GetTransformedRefReference()
			sibling := lowProperty.GetTransformedRefSiblingSchema()
			if reference != "" && nullableSibling(sibling) {
				typeStatement := jen.Id(schemaNameFromReference(reference))
				return jen.Op("*").Add(typeStatement)
			}
		}
	}
	if property.IsReference() {
		typeStatement := jen.Id(schemaNameFromReference(property.GetReference()))
		lowProperty := property.GoLow()
		lowSchema := lowProperty.Schema()
		if lowSchema != nil && !lowSchema.Nullable.IsEmpty() && lowSchema.Nullable.Value {
			return jen.Op("*").Add(typeStatement)
		}
		return typeStatement
	}

	schema := property.Schema()
	if schema == nil || len(schema.Type) == 0 {
		return jen.Interface()
	}

	switch schema.Type[0] {
	case "array":
		if schema.Items != nil && schema.Items.IsA() {
			return jen.Index().Add(propertyType(schema.Items.A))
		}
		return jen.Index().Interface()
	case "boolean":
		return jen.Bool()
	case "integer":
		return jen.Int()
	case "number":
		return jen.Float64()
	case "string":
		return jen.String()
	default:
		return jen.Interface()
	}
}

func schemaNameFromReference(reference string) string {
	const schemaReferencePrefix = "#/components/schemas/"
	return strings.TrimPrefix(reference, schemaReferencePrefix)
}

func nullableSibling(node *yaml.Node) bool {
	if node == nil {
		return false
	}
	if node.Kind == 4 {
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i]
			value := node.Content[i+1]
			if key.Value == "nullable" && value.Value == "true" {
				return true
			}
		}
	}
	for _, child := range node.Content {
		if nullableSibling(child) {
			return true
		}
	}
	return false
}

func GetModels(doc v3.Document) (map[string]string, error) {
	models := make(map[string]string)

	if doc.Components != nil && doc.Components.Schemas != nil {
		for schemaName, schema := range doc.Components.Schemas.FromOldest() {
			model, err := createModel(schemaName, schema)
			if err != nil {
				return nil, err
			}
			models[schemaName] = model
		}
	}

	return models, nil
}
