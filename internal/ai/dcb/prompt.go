package dcb

import (
	_ "embed"

	"github.com/hpcsc/emod/internal/ast"
)

//go:embed brief.md
var brief string

func SystemPrompt(model *ast.Model, contextName string) string {
	return brief
}
