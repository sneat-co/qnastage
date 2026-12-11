package founding4qnastage

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestNoLegacyRefundPathsInQnAStage (A.2-4 / G2-03) verifies via Go AST walk that
// no package in qnastage/backend references RefundToSource or
// CreditAndReserveServiceWithdrawalTx (which bypass moneymodule S1 reversal state).
func TestNoLegacyRefundPathsInQnAStage(t *testing.T) {
	backendRoot := filepath.Clean("..")
	fset := token.NewFileSet()
	forbidden := map[string]bool{
		"RefundToSource":                      true,
		"CreditAndReserveServiceWithdrawalTx": true,
	}

	var violations []string
	err := filepath.WalkDir(backendRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "audit_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && forbidden[id.Name] {
				pos := fset.Position(id.Pos())
				violations = append(violations, pos.String()+": forbidden symbol "+id.Name)
			}
			return true
		})
		return nil
	})
	require.NoError(t, err)
	require.Empty(t, violations)
}
