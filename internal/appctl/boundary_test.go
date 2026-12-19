package appctl

import (
	"bufio"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestCLIImportsOnlyHTTPAndShortIDs keeps appctl a REST-only client. Production
// code may import the standard library (except database/sql) and the short-ID
// codec, and nothing that reaches a database, a driver, or an application
// service. Test files may import project packages, but never the Clients
// package: a generated application without the Clients profile removes that
// package, and a test import of it breaks generation.
func TestCLIImportsOnlyHTTPAndShortIDs(t *testing.T) {
	module, err := modulePath("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, name := range files {
		isTest := strings.HasSuffix(name, "_test.go")
		checked++
		parsed, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range parsed.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if problem := cliImportProblem(name, path, module, isTest); problem != "" {
				t.Fatal(problem)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no CLI sources were checked")
	}
}

func TestCLIImportBoundaryAllowsAndRejects(t *testing.T) {
	const module = "example.test/app"
	const shortID = module + "/internal/platform/id"
	cases := []struct {
		name   string
		source string
		path   string
		isTest bool
		reject bool
	}{
		{name: "stdlib HTTP is allowed", source: "run.go", path: "net/http"},
		{name: "stdlib JSON is allowed", source: "run.go", path: "encoding/json"},
		{name: "short ID codec is allowed", source: "run.go", path: shortID},
		{name: "database/sql is rejected", source: "run.go", path: "database/sql", reject: true},
		{name: "database/sql driver is rejected", source: "run.go", path: "database/sql/driver", reject: true},
		{name: "sqlite driver is rejected", source: "run.go", path: "modernc.org/sqlite", reject: true},
		{name: "pgx is rejected", source: "run.go", path: "github.com/jackc/pgx/v5", reject: true},
		{name: "database package is rejected", source: "run.go", path: module + "/internal/platform/database", reject: true},
		{name: "clients package is rejected", source: "run.go", path: module + "/internal/clients", reject: true},
		{name: "clients subpackage is rejected", source: "run.go", path: module + "/internal/clients/extra", reject: true},
		{name: "identity package is rejected", source: "run.go", path: module + "/internal/identity", reject: true},
		{name: "lookalike package is still outside production allowlist", source: "run.go", path: module + "/internal/clientsextra", reject: true},
		{name: "test may import project package", source: "run_test.go", path: module + "/internal/bootstrap", isTest: true},
		{name: "test may import root package", source: "run_test.go", path: module + "/internal/appmodules/root", isTest: true},
		{name: "test may import lookalike clients package", source: "run_test.go", path: module + "/internal/clientsextra", isTest: true},
		{name: "test cannot import clients", source: "run_test.go", path: module + "/internal/clients", isTest: true, reject: true},
		{name: "test cannot import clients subpackage", source: "run_test.go", path: module + "/internal/clients/extra", isTest: true, reject: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			problem := cliImportProblem(tc.source, tc.path, module, tc.isTest)
			if (problem != "") != tc.reject {
				t.Fatalf("cliImportProblem(%q, %t) = %q, want rejected=%t", tc.path, tc.isTest, problem, tc.reject)
			}
		})
	}
}

func cliImportProblem(source, path, module string, isTest bool) string {
	if path == module+"/internal/clients" || strings.HasPrefix(path, module+"/internal/clients/") {
		return fmt.Sprintf("%s imports %q; no appctl file may import the Clients package", source, path)
	}
	if isTest {
		return ""
	}
	if isStdlibImport(path) && path != "database/sql" && !strings.HasPrefix(path, "database/sql/") {
		return ""
	}
	if path == module+"/internal/platform/id" {
		return ""
	}
	return fmt.Sprintf("%s imports %q; appctl may import only the standard library (except database/sql) and %s/internal/platform/id",
		source, path, module)
}

func isStdlibImport(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return first != "" && strings.IndexByte(first, '.') < 0
}

func modulePath(name string) (string, error) {
	file, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("%s has no module directive", name)
}
