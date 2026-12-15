package processor

import (
	"bytes"
	"strconv"

	"github.com/dave/jennifer/jen"
)

const ginPackage = "github.com/gin-gonic/gin"

func renderGinWrapper(name string, controller *controllerInterface, modelPath, interfacePath string) (string, error) {
	wrapper := name + "GinWrapper"
	file := jen.NewFile("wrappers")
	file.ImportAlias(interfacePath, "interfaces")
	file.ImportAlias(modelPath, "model")
	file.ImportAlias(controllerContextPackage, "cmodel")
	file.ImportAlias(controllerErrorPackage, "api")
	file.ImportAlias(ginPackage, "gin")

	file.Type().Id(wrapper).Struct(jen.Id("controller").Qual(interfacePath, name))
	file.Func().Id("New"+wrapper).Params(
		jen.Id("controller").Qual(interfacePath, name),
		jen.Id("engine").Op("*").Qual(ginPackage, "Engine"),
	).Op("*").Id(wrapper).BlockFunc(func(g *jen.Group) {
		g.Id("w").Op(":=").Op("&").Id(wrapper).Values(jen.Dict{jen.Id("controller"): jen.Id("controller")})
		for _, method := range controller.methods {
			route, _ := ginRoute(method.path)
			g.Id("engine").Dot("Handle").Call(jen.Lit(method.verb), jen.Lit(route), jen.Id("w").Dot(method.name))
		}
		g.Return(jen.Id("w"))
	})
	renderGinHelpers(file, wrapper)
	for _, method := range controller.methods {
		if method.bodyType != "" {
			renderGinJSONHelper(file, wrapper)
			break
		}
	}
	for _, method := range controller.methods {
		renderGinMethod(file, wrapper, modelPath, method)
	}
	var output bytes.Buffer
	if err := file.Render(&output); err != nil {
		return "", err
	}
	return output.String(), nil
}

func ginReceiver(wrapper string) *jen.Statement {
	return jen.Id("w").Op("*").Id(wrapper)
}

func ginContext() *jen.Statement {
	return jen.Id("c").Op("*").Qual(ginPackage, "Context")
}

func ginErrorResponse(errors jen.Code) *jen.Statement {
	return jen.Qual(controllerErrorPackage, "ErrorResponse").Values(jen.Dict{
		jen.Id("Errors"): errors,
	})
}

func ginValidationError(field, message jen.Code) *jen.Statement {
	return jen.Index().Qual(controllerErrorPackage, "Error").Values(
		jen.Qual(controllerErrorPackage, "CreateError").Call(field, message),
	)
}

func ginInvalidStatus() *jen.Statement {
	return jen.Id("status").Op("<").Lit(200).Op("||").Id("status").Op(">").Lit(599)
}

func ginNoBodyStatus() *jen.Statement {
	return jen.Id("status").Op("==").Lit(204).Op("||").
		Id("status").Op("==").Lit(205).Op("||").
		Id("status").Op("==").Lit(304)
}

func renderGinHelpers(file *jen.File, wrapper string) {
	file.Func().Params(ginReceiver(wrapper)).Id("badRequest").Params(
		ginContext(), jen.Id("field").Op(",").Id("message").String(),
	).Block(
		jen.Id("c").Dot("AbortWithStatusJSON").Call(
			jen.Lit(400), ginErrorResponse(ginValidationError(jen.Id("field"), jen.Id("message"))),
		),
	)

	file.Func().Params(ginReceiver(wrapper)).Id("errorFailed").Params(
		jen.Id("e").Qual(controllerErrorPackage, "Error"),
	).Bool().BlockFunc(func(g *jen.Group) {
		g.If(jen.Id("e").Op("==").Nil()).Block(jen.Return(jen.False()))
		g.Id("value").Op(":=").Qual("reflect", "ValueOf").Call(jen.Id("e"))
		g.Switch(jen.Id("value").Dot("Kind").Call()).Block(
			jen.Case(
				jen.Qual("reflect", "Chan"), jen.Qual("reflect", "Func"), jen.Qual("reflect", "Interface"),
				jen.Qual("reflect", "Map"), jen.Qual("reflect", "Pointer"), jen.Qual("reflect", "Slice"),
			).Line().If(jen.Id("value").Dot("IsNil").Call()).Block(jen.Return(jen.False())),
		)
		g.Return(jen.Id("e").Dot("Fail").Call())
	})

	file.Func().Params(ginReceiver(wrapper)).Id("writeError").Params(
		ginContext(), jen.Id("e").Qual(controllerErrorPackage, "Error"),
	).BlockFunc(func(g *jen.Group) {
		g.Id("status").Op(":=").Id("e").Dot("StatusCode").Call()
		g.If(ginInvalidStatus()).Block(jen.Id("w").Dot("badStatus").Call(jen.Id("c")), jen.Return())
		g.If(ginNoBodyStatus()).Block(jen.Id("c").Dot("AbortWithStatus").Call(jen.Id("status")), jen.Return())
		g.Id("errs").Op(":=").Id("e").Dot("Errors").Call()
		g.If(jen.Len(jen.Id("errs")).Op("==").Lit(0)).Block(
			jen.Id("errs").Op("=").Index().Qual(controllerErrorPackage, "Error").Values(jen.Id("e")),
		)
		g.Id("c").Dot("AbortWithStatusJSON").Call(jen.Id("status"), ginErrorResponse(jen.Id("errs")))
	})

	file.Func().Params(ginReceiver(wrapper)).Id("badStatus").Params(ginContext()).Block(
		jen.Id("c").Dot("AbortWithStatusJSON").Call(
			jen.Lit(500), ginErrorResponse(ginValidationError(jen.Lit(""), jen.Lit("invalid controller status"))),
		),
	)

	file.Func().Params(ginReceiver(wrapper)).Id("writeSuccess").Params(
		ginContext(), jen.Id("status").Int(), jen.Id("body").Id("any"), jen.Id("hasBody").Bool(),
	).BlockFunc(func(g *jen.Group) {
		g.If(ginInvalidStatus()).Block(jen.Id("w").Dot("badStatus").Call(jen.Id("c")), jen.Return())
		g.If(jen.Op("!").Id("hasBody").Op("||").Add(ginNoBodyStatus())).Block(
			jen.Id("c").Dot("Status").Call(jen.Id("status")), jen.Return(),
		)
		g.Id("c").Dot("JSON").Call(jen.Id("status"), jen.Id("body"))
	})
}

func renderGinJSONHelper(file *jen.File, wrapper string) {
	file.Func().Params(ginReceiver(wrapper)).Id("readJSON").Params(
		ginContext(), jen.Id("target").Id("any"),
	).Error().BlockFunc(func(g *jen.Group) {
		g.If(jen.Id("c").Dot("Request").Dot("Body").Op("==").Nil()).Block(jen.Return(jen.Qual("io", "EOF")))
		g.Id("decoder").Op(":=").Qual("encoding/json", "NewDecoder").Call(jen.Id("c").Dot("Request").Dot("Body"))
		g.If(
			jen.Id("err").Op(":=").Id("decoder").Dot("Decode").Call(jen.Id("target")),
			jen.Id("err").Op("!=").Nil(),
		).Block(jen.Return(jen.Id("err")))
		g.Var().Id("extra").Id("any")
		g.If(
			jen.Id("err").Op(":=").Id("decoder").Dot("Decode").Call(jen.Op("&").Id("extra")),
			jen.Id("err").Op("!=").Qual("io", "EOF"),
		).Block(
			jen.If(jen.Id("err").Op("==").Nil()).Block(
				jen.Return(jen.Qual("fmt", "Errorf").Call(jen.Lit("multiple JSON values"))),
			),
			jen.Return(jen.Id("err")),
		)
		g.Return(jen.Nil())
	})
}

func ginBadInput(field, message string) []jen.Code {
	return []jen.Code{
		jen.Id("w").Dot("badRequest").Call(jen.Id("c"), jen.Lit(field), jen.Lit(message)),
		jen.Return(),
	}
}

func renderGinMethod(file *jen.File, wrapper, modelPath string, method controllerMethod) {
	file.Func().Params(ginReceiver(wrapper)).Id(method.name).Params(ginContext()).BlockFunc(func(g *jen.Group) {
		args := []jen.Code{jen.Qual(controllerContextPackage, "GetContext").Call(jen.Id("c"))}
		index := 0
		for _, param := range method.inputs {
			if param.In != "path" {
				continue
			}
			variable, raw := "arg"+strconv.Itoa(index), "raw"+strconv.Itoa(index)
			g.Id(raw).Op(":=").Id("c").Dot("Param").Call(jen.Lit(param.Name))
			renderGinParse(g, variable, jen.Id(raw), param.Schema.Schema().Type[0], param.Name)
			args = append(args, jen.Id(variable))
			index++
		}
		if method.bodyType != "" {
			g.Var().Id("body").Op("*").Qual(modelPath, method.bodyType)
			g.Id("errBody").Op(":=").Id("w").Dot("readJSON").Call(jen.Id("c"), jen.Op("&").Id("body"))
			g.If(jen.Id("errBody").Op("!=").Nil().Op("&&").Id("errBody").Op("!=").Qual("io", "EOF")).
				Block(ginBadInput("body", "invalid JSON body")...)
			if method.bodyRequired {
				g.If(jen.Id("errBody").Op("==").Qual("io", "EOF").Op("||").Id("body").Op("==").Nil()).
					Block(ginBadInput("body", "required body is missing")...)
				args = append(args, jen.Op("*").Id("body"))
			} else {
				args = append(args, jen.Id("body"))
			}
		}
		hasQuery := false
		for _, param := range method.inputs {
			hasQuery = hasQuery || param.In == "query"
		}
		if hasQuery {
			g.Id("query").Op(":=").Op("&").Qual(modelPath, method.name+"QueryParams").Values()
			for _, param := range method.inputs {
				if param.In != "query" {
					continue
				}
				typ, array, _ := ginQueryType(param)
				field, _ := exportedIdentifier(param.Name)
				condition := g.If(
					jen.List(jen.Id("values"), jen.Id("present")).Op(":=").Id("c").Dot("GetQueryArray").Call(jen.Lit(param.Name)),
					jen.Id("present"),
				).BlockFunc(func(block *jen.Group) {
					if array {
						goType := map[string]string{"string": "string", "integer": "int", "number": "float64", "boolean": "bool"}[typ]
						block.Id("parsed").Op(":=").Make(jen.Index().Id(goType), jen.Lit(0), jen.Len(jen.Id("values")))
						block.For(jen.List(jen.Id("_"), jen.Id("raw")).Op(":=").Range().Id("values")).BlockFunc(func(loop *jen.Group) {
							renderGinParse(loop, "value", jen.Id("raw"), typ, param.Name)
							loop.Id("parsed").Op("=").Append(jen.Id("parsed"), jen.Id("value"))
						})
						block.Id("query").Dot(field).Op("=").Op("&").Id("parsed")
					} else {
						block.If(jen.Len(jen.Id("values")).Op("!=").Lit(1)).Block(ginBadInput(param.Name, "expected one value")...)
						renderGinParse(block, "value", jen.Id("values").Index(jen.Lit(0)), typ, param.Name)
						block.Id("query").Dot(field).Op("=").Op("&").Id("value")
					}
				})
				if param.Required != nil && *param.Required {
					condition.Else().Block(ginBadInput(param.Name, "required parameter is missing")...)
				}
			}
			args = append(args, jen.Id("query"))
		}
		results := []jen.Code{jen.Id("statusCode")}
		if method.response != "" {
			results = append(results, jen.Id("response"))
		}
		results = append(results, jen.Id("controllerError"))
		g.List(results...).Op(":=").Id("w").Dot("controller").Dot(method.name).Call(args...)
		g.If(jen.Id("w").Dot("errorFailed").Call(jen.Id("controllerError"))).Block(
			jen.Id("w").Dot("writeError").Call(jen.Id("c"), jen.Id("controllerError")), jen.Return(),
		)
		g.Id("status").Op(":=").Lit(method.successStatus)
		g.If(jen.Id("statusCode").Op("!=").Nil()).Block(jen.Id("status").Op("=").Op("*").Id("statusCode"))
		if method.response != "" {
			g.Id("w").Dot("writeSuccess").Call(jen.Id("c"), jen.Id("status"), jen.Id("response"), jen.True())
		} else {
			g.Id("w").Dot("writeSuccess").Call(jen.Id("c"), jen.Id("status"), jen.Nil(), jen.False())
		}
	})
}

func renderGinParse(g *jen.Group, target string, raw jen.Code, typ, field string) {
	if typ == "string" {
		g.Id(target).Op(":=").Add(raw)
		return
	}
	if typ == "boolean" {
		g.If(jen.Add(raw).Op("!=").Lit("true").Op("&&").Add(raw).Op("!=").Lit("false")).
			Block(ginBadInput(field, "invalid parameter value")...)
	}
	conversion := map[string]string{"integer": "Atoi", "number": "ParseFloat", "boolean": "ParseBool"}[typ]
	args := []jen.Code{raw}
	if typ == "number" {
		args = append(args, jen.Lit(64))
	}
	g.List(jen.Id(target), jen.Id("err")).Op(":=").Qual("strconv", conversion).Call(args...)
	g.If(jen.Id("err").Op("!=").Nil()).Block(ginBadInput(field, "invalid parameter value")...)
	if typ == "number" {
		g.If(
			jen.Qual("math", "IsNaN").Call(jen.Id(target)).Op("||").
				Qual("math", "IsInf").Call(jen.Id(target), jen.Lit(0)),
		).Block(ginBadInput(field, "invalid parameter value")...)
	}
}
