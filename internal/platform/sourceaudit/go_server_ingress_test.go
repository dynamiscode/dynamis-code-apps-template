package sourceaudit

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// This checks first-party packages compiled into cmd/server in this build.
// Other build configurations and third-party implementations are separate
// review boundaries. Merely passing this diagnostic is not ingress closure.
func TestIngressNoDefaultOrAlternateServer(t *testing.T) {
	fixture := loadProductionGoFixture(t)
	root := fixture.packageByPath(t, fixture.module+"/cmd/server")
	seen := map[string]bool{}
	var findings []string
	serverLiterals, serveCalls := 0, 0
	var visit func(*packages.Package)
	visit = func(pkg *packages.Package) {
		if pkg == nil || seen[pkg.PkgPath] || !strings.HasPrefix(pkg.PkgPath, fixture.module+"/") {
			return
		}
		seen[pkg.PkgPath] = true
		if loaded := fixture.byPath[pkg.PkgPath]; loaded != nil {
			pkg = loaded
		}
		literals, serves, packageFindings := auditServerIngressPackage(pkg, fixture.module)
		serverLiterals += literals
		serveCalls += serves
		findings = append(findings, packageFindings...)
		for _, imported := range pkg.Imports {
			if imported != nil && strings.HasPrefix(imported.PkgPath, fixture.module+"/") {
				visit(imported)
			}
		}
	}
	visit(root)
	if serverLiterals == 0 {
		findings = append(findings, "no approved HTTP server construction found in cmd/server dependencies")
	}
	if serveCalls == 0 {
		findings = append(findings, "no explicit HTTP server entry found in cmd/server dependencies")
	}
	if len(findings) != 0 {
		t.Fatalf("unapproved HTTP ingress:\n%s", strings.Join(findings, "\n"))
	}
}

func auditServerIngressPackage(pkg *packages.Package, module string) (int, int, []string) {
	if pkg == nil {
		return 0, 0, []string{"nil package"}
	}
	if len(pkg.Errors) != 0 {
		return 0, 0, []string{fmt.Sprintf("type check %s: %v", pkg.PkgPath, pkg.Errors)}
	}
	if pkg.TypesInfo == nil || pkg.Types == nil || pkg.Fset == nil {
		return 0, 0, []string{fmt.Sprintf("package %s lacks typed syntax", pkg.PkgPath)}
	}
	info := pkg.TypesInfo
	var findings []string
	serverLiterals, serveCalls := 0, 0
	for _, file := range pkg.Syntax {
		if file == nil {
			findings = append(findings, fmt.Sprintf("package %s has nil syntax file", pkg.PkgPath))
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.CompositeLit)
			if !ok {
				return true
			}
			literalType := info.TypeOf(literal)
			if !isNamedTypeInPackage(literalType, "net/http", "Server") {
				return true
			}
			serverLiterals++
			position := pkg.Fset.Position(literal.Pos())
			if pkg.PkgPath != module+"/internal/httpapi" {
				findings = append(findings, fmt.Sprintf("unapproved HTTP server construction at %s (package %s)", position, pkg.PkgPath))
				return true
			}
			if !serverLiteralBindsHandler(literal, literalType) {
				findings = append(findings, fmt.Sprintf("HTTP server construction without an explicit handler at %s", position))
			}
			return true
		})
	}
	for id, object := range info.Uses {
		if object == nil || object.Pkg() == nil || object.Pkg().Path() != "net/http" {
			continue
		}
		position := pkg.Fset.Position(id.Pos())
		switch object.Name() {
		case "DefaultServeMux", "ListenAndServe", "ListenAndServeTLS", "ServeTLS":
			findings = append(findings, fmt.Sprintf("unsupported HTTP ingress %s at %s (package %s)", object.Name(), position, pkg.PkgPath))
		case "Handle", "HandleFunc":
			fn, ok := object.(*types.Func)
			if !ok || fn.Signature().Recv() == nil {
				findings = append(findings, fmt.Sprintf("unsupported default mux registration at %s (package %s)", position, pkg.PkgPath))
			}
		case "Serve":
			fn, ok := object.(*types.Func)
			if !ok {
				continue
			}
			if fn.FullName() != "(*net/http.Server).Serve" {
				findings = append(findings, fmt.Sprintf("unapproved server entry at %s (package %s)", position, pkg.PkgPath))
				continue
			}
			serveCalls++
			if pkg.PkgPath != module+"/internal/bootstrap" {
				findings = append(findings, fmt.Sprintf("unapproved server entry at %s (package %s)", position, pkg.PkgPath))
			}
		}
	}
	return serverLiterals, serveCalls, findings
}

func serverLiteralBindsHandler(literal *ast.CompositeLit, typ types.Type) bool {
	named, ok := dereferenceNamed(typ)
	if !ok || named.Obj().Name() != "Server" || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != "net/http" {
		return false
	}
	structType, ok := named.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	handlerIndex := -1
	for i := range structType.NumFields() {
		if structType.Field(i).Name() == "Handler" {
			handlerIndex = i
			break
		}
	}
	if handlerIndex < 0 {
		return false
	}
	for i, element := range literal.Elts {
		key := ""
		value := element
		if entry, ok := element.(*ast.KeyValueExpr); ok {
			if ident, ok := entry.Key.(*ast.Ident); ok {
				key = ident.Name
			}
			value = entry.Value
		} else if i < structType.NumFields() {
			key = structType.Field(i).Name()
		}
		if key != "Handler" {
			continue
		}
		if ident, ok := ast.Unparen(value).(*ast.Ident); ok && ident.Name == "nil" {
			return false
		}
		return value != nil
	}
	return false
}

func dereferenceNamed(typ types.Type) (*types.Named, bool) {
	if typ == nil {
		return nil, false
	}
	if pointer, ok := typ.(*types.Pointer); ok {
		typ = pointer.Elem()
	}
	named, ok := typ.(*types.Named)
	return named, ok
}

func isNamedTypeInPackage(typ types.Type, path, name string) bool {
	named, ok := dereferenceNamed(typ)
	if !ok || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == path && named.Obj().Name() == name
}

func typePathString(typ types.Type) string {
	if typ == nil {
		return ""
	}
	return types.TypeString(typ, func(pkg *types.Package) string {
		if pkg == nil {
			return ""
		}
		return pkg.Path()
	})
}

func isHTTPHandlerType(typ types.Type) bool {
	return typePathString(typ) == "net/http.Handler"
}

func isRouterType(typ types.Type, module string) bool {
	return isNamedTypeInPackage(typ, module+"/internal/httpapi", "Router")
}
