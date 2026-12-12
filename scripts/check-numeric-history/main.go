// Command check-numeric-history prevents production code from using obsolete numeric migration history.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var numericHistory = regexp.MustCompile(`(?i)\bschema_migrations\b`)

const migrationRunner = "internal/platform/database/migrate.go"
const foundation = "internal/platform/database/migrations/template_20200101000001_88b68a73-fa0c-4a31-bbb5-fff5b05284b5_foundation.sql"

// The synced template copies carry identical legacy foundation content.
var foundationCopies = map[string]bool{
	"internal/appmodules/core/migrations/migrations/template_20200101000001_88b68a73-fa0c-4a31-bbb5-fff5b05284b5_foundation.sql":                                true,
	"internal/scaffold/starter/base/internal/appmodules/core/migrations/migrations/template_20200101000001_88b68a73-fa0c-4a31-bbb5-fff5b05284b5_foundation.sql": true,
}

const foundationSQL = "CREATE TABLE IF NOT EXISTS schema_migrations (\n    version BIGINT PRIMARY KEY,\n    applied_at TEXT NOT NULL\n);"

func literalString(expr ast.Expr) (string, bool) {
	switch expr := expr.(type) {
	case *ast.BasicLit:
		if expr.Kind == token.STRING {
			value, err := strconv.Unquote(expr.Value)
			return value, err == nil
		}
	case *ast.ParenExpr:
		return literalString(expr.X)
	case *ast.BinaryExpr:
		if expr.Op == token.ADD {
			left, leftOK := literalString(expr.X)
			right, rightOK := literalString(expr.Y)
			return left + right, leftOK && rightOK
		}
	}
	return "", false
}

func detectionArguments(decl ast.Decl, path string) map[token.Pos]bool {
	allowed := make(map[token.Pos]bool)
	fn, ok := decl.(*ast.FuncDecl)
	if !ok || path != migrationRunner || fn.Name.Name != "migrateFS" {
		return allowed
	}
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fun := call.Fun.(type) {
		case *ast.Ident:
			if fun.Name == "migrationTableExists" && len(call.Args) == 4 {
				if value, ok := literalString(call.Args[3]); ok && value == "schema_migrations" {
					allowed[call.Args[3].Pos()] = true
				}
			}
		case *ast.SelectorExpr:
			receiver, ok := fun.X.(*ast.Ident)
			if ok && receiver.Name == "tx" && fun.Sel.Name == "QueryRowContext" && len(call.Args) == 2 {
				if value, ok := literalString(call.Args[1]); ok && value == "SELECT EXISTS (SELECT 1 FROM schema_migrations)" {
					allowed[call.Args[1].Pos()] = true
				}
			}
		}
		return true
	})
	return allowed
}

func check(root string) error {
	var violations []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			if rel != "." && strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			switch entry.Name() {
			case "node_modules", "vendor", "testdata", "scripts":
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		if strings.HasSuffix(rel, ".sql") {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if numericHistory.Match(data) && !((rel == foundation || foundationCopies[rel]) && strings.TrimSpace(string(data)) == foundationSQL) {
				violations = append(violations, rel)
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return fmt.Errorf("parse %s: %w", rel, err)
		}
		for _, decl := range file.Decls {
			allowed := detectionArguments(decl, rel)
			ast.Inspect(decl, func(node ast.Node) bool {
				expr, ok := node.(ast.Expr)
				if !ok {
					return true
				}
				value, constant := literalString(expr)
				if !constant {
					return true
				}
				const diagnostic = "numeric schema_migrations contains history: inventory the original migration files and perform a reviewed deployment-specific conversion; do not erase the database"
				if numericHistory.MatchString(value) && !allowed[expr.Pos()] && !(rel == migrationRunner && value == diagnostic) {
					violations = append(violations, fmt.Sprintf("%s:%d", rel, fset.Position(expr.Pos()).Line))
				}
				return false
			})
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(violations) != 0 {
		return fmt.Errorf("obsolete numeric migration history referenced outside detection:\n%s", strings.Join(violations, "\n"))
	}
	return nil
}

func main() {
	root := "."
	if len(os.Args) > 2 {
		fmt.Fprintln(os.Stderr, "usage: check-numeric-history [root]")
		os.Exit(2)
	}
	if len(os.Args) == 2 {
		root = os.Args[1]
	}
	if err := check(root); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
