package scaffold

import (
	"strings"

	"github.com/iancoleman/strcase"
)

// CodeGenParams exposes consistent names to embedded templates.
// Table is a simple plural default; domain-specific pluralization belongs in the template.
type CodeGenParams struct {
	APIPascal        string
	EntityPascal     string
	EntityAllLower   string
	EntityCamel      string
	EntitySnake      string
	EntityUpperSnake string
	EntityKebab      string
	Table            string
	Name             string
	Type             string
	Import           string
	Module           string

	// Framework is the gothend import path generated code builds on.
	Framework string
}

// FrameworkModule is the import path of the framework every generated service
// depends on.
const FrameworkModule = "github.com/pivotkernel/gothend"

func NewCodeGenParams(api, name string) CodeGenParams {
	snake := strcase.ToSnake(name)
	pascal := strcase.ToCamel(name)
	return CodeGenParams{
		APIPascal:        strcase.ToCamel(api),
		EntityPascal:     pascal,
		EntityAllLower:   strings.ReplaceAll(snake, "_", ""),
		EntityCamel:      strcase.ToLowerCamel(name),
		EntitySnake:      snake,
		EntityUpperSnake: strings.ToUpper(snake),
		EntityKebab:      strcase.ToKebab(name),
		Table:            snake + "s",
		Name:             name, Type: pascal, Module: api,
		Framework: FrameworkModule,
	}
}
