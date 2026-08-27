package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestApplicationKeysUseTheRegistry is the key-routing counterpart to the terminal
// sink manifest. Escape is deliberately hardwired. Enter is direct only where a
// textarea must get its newline before an overlapping application alias is considered.
func TestApplicationKeysUseTheRegistry(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	enterTextEditing := map[string]bool{
		"bulk_reply.go":   true,
		"compose.go":      true,
		"contact_form.go": true,
		"event_form.go":   true,
	}
	files := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(files, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.SelectorExpr:
				pkg, ok := node.X.(*ast.Ident)
				if !ok || pkg.Name != "tea" || !strings.HasPrefix(node.Sel.Name, "Key") {
					return true
				}
				switch node.Sel.Name {
				case "KeyPressMsg", "KeyEscape":
				case "KeyEnter":
					if !enterTextEditing[name] {
						t.Errorf("%s:%d handles Enter outside the keymap", name, files.Position(node.Pos()).Line)
					}
				default:
					t.Errorf("%s:%d handles %s outside the keymap", name, files.Position(node.Pos()).Line, node.Sel.Name)
				}
			case *ast.SwitchStmt:
				if isStringCall(node.Tag) && name != "prompt.go" {
					t.Errorf("%s:%d switches directly on a key string", name, files.Position(node.Pos()).Line)
				}
			case *ast.BinaryExpr:
				value, direct := comparedKeyLiteral(node.X, node.Y)
				if !direct {
					value, direct = comparedKeyLiteral(node.Y, node.X)
				}
				if direct && (name != "tui.go" || value != "ctrl+c") {
					t.Errorf("%s:%d compares application key %q outside the keymap", name, files.Position(node.Pos()).Line, value)
				}
			}
			return true
		})
	}
}

func comparedKeyLiteral(keyExpr, valueExpr ast.Expr) (string, bool) {
	literal, ok := valueExpr.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(literal.Value)
	if err != nil {
		return "", false
	}
	if isStringCall(keyExpr) {
		return value, true
	}
	identifier, ok := keyExpr.(*ast.Ident)
	return value, ok && assignedFromStringCall(identifier)
}

func assignedFromStringCall(identifier *ast.Ident) bool {
	if identifier.Obj == nil {
		return false
	}
	assignment, ok := identifier.Obj.Decl.(*ast.AssignStmt)
	if !ok {
		return false
	}
	for i, left := range assignment.Lhs {
		declared, ok := left.(*ast.Ident)
		if ok && declared.Obj == identifier.Obj && i < len(assignment.Rhs) {
			return isStringCall(assignment.Rhs[i])
		}
	}
	return false
}

func isStringCall(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "String" {
		return false
	}
	receiver, ok := selector.X.(*ast.Ident)
	return ok && (receiver.Name == "msg" || receiver.Name == "key")
}
