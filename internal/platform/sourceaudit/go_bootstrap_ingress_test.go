package sourceaudit

import (
	"go/ast"
	"go/types"
	"testing"

	"golang.org/x/tools/go/packages"
)

// Diagnostic only: the live root mount inventory is checked separately from
// the downstream leaf handlers, their raw transports and their consumers.
func TestIngressExistingBootstrapMounts(t *testing.T) {
	found, err := packages.Load(&packages.Config{
		Dir: "../../..", Mode: packages.NeedName | packages.NeedSyntax | packages.NeedTypes |
			packages.NeedTypesInfo | packages.NeedModule,
	}, "./internal/bootstrap")
	if err != nil || len(found) != 1 {
		t.Fatalf("load bootstrap: %v", err)
	}
	pkg := found[0]
	if len(pkg.Errors) != 0 || pkg.Module == nil {
		t.Fatalf("type check bootstrap: %v", pkg.Errors)
	}
	remaining := map[string]func(*testing.T, *packages.Package, *ast.BlockStmt){
		"New": testBootstrapMounts,
		"Run": testBootstrapServe,
	}
	for _, file := range pkg.Syntax {
		for _, node := range file.Decls {
			if fn, ok := node.(*ast.FuncDecl); ok && fn.Recv == nil {
				if check := remaining[fn.Name.Name]; check != nil {
					check(t, pkg, fn.Body)
					delete(remaining, fn.Name.Name)
				}
			}
		}
	}
	for name := range remaining {
		t.Errorf("bootstrap.%s missing", name)
	}
}

func testBootstrapServe(t *testing.T, pkg *packages.Package, body *ast.BlockStmt) {
	t.Helper()
	index := indexIngressAliases(body, pkg.TypesInfo)
	count := 0
	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || !bootstrapCall(index, call, "net/http", "Serve") {
			return true
		}
		count++
		method, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			t.Error("bootstrap Serve must be a direct server method")
			return true
		}
		id, ok := method.X.(*ast.Ident)
		if !ok || index.blocked[pkg.TypesInfo.Uses[id]] {
			t.Error("bootstrap Serve receiver is not a stable local")
			return true
		}
		producer, ok := index.targets[pkg.TypesInfo.Uses[id]].(*ast.CallExpr)
		if !ok || !bootstrapCall(index, producer, pkg.Module.Path+"/internal/httpapi", "NewServer") || len(producer.Args) != 2 {
			t.Error("bootstrap Serve receiver lacks typed NewServer producer")
			return true
		}
		field, ok := producer.Args[1].(*ast.SelectorExpr)
		if !ok {
			t.Error("NewServer handler must be a selected App.Handler")
			return true
		}
		selection := pkg.TypesInfo.Selections[field]
		if selection == nil || selection.Kind() != types.FieldVal || selection.Obj().Name() != "Handler" ||
			types.TypeString(selection.Recv(), func(other *types.Package) string { return other.Path() }) != "*"+pkg.PkgPath+".App" {
			t.Error("NewServer handler is not bootstrap.App.Handler")
		}
		return true
	})
	if count != 1 {
		t.Errorf("found %d Serve destinations in bootstrap.Run, want 1", count)
	}
}

func testBootstrapMounts(t *testing.T, pkg *packages.Package, body *ast.BlockStmt) {
	t.Helper()
	index := indexIngressAliases(body, pkg.TypesInfo)
	isSharedRouter := func(expr ast.Expr) bool {
		router, ok := expr.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		selection := pkg.TypesInfo.Selections[router]
		shared, ok := router.X.(*ast.Ident)
		if !ok || selection == nil || selection.Obj().Name() != "Router" ||
			types.TypeString(selection.Recv(), func(other *types.Package) string { return other.Path() }) != "*"+pkg.Module.Path+"/internal/appmodules/base.Services" {
			return false
		}
		object := pkg.TypesInfo.Uses[shared]
		producer, ok := index.targets[object].(*ast.CallExpr)
		return ok && !index.blocked[object] && bootstrapCall(index, producer, pkg.Module.Path+"/internal/appmodules/base", "NewServices")
	}
	var rootMounts, handlers int
	ast.Inspect(body, func(node ast.Node) bool {
		if field, ok := node.(*ast.KeyValueExpr); ok {
			if key, ok := field.Key.(*ast.Ident); ok && key.Name == "Handler" {
				handlers++
				outer, ok := field.Value.(*ast.CallExpr)
				if !ok || !bootstrapCall(index, outer, pkg.Module.Path+"/internal/platform/telemetry", "HTTPHandler") || len(outer.Args) != 1 {
					t.Error("app handler must enter through the typed telemetry wrapper")
					return true
				}
				local, ok := outer.Args[0].(*ast.CallExpr)
				if !ok || !bootstrapCall(index, local, pkg.PkgPath, "localHTTPOnly") || len(local.Args) != 2 {
					t.Error("app handler must enter through the local HTTP guard")
					return true
				}
				inner, ok := local.Args[0].(*ast.CallExpr)
				if !ok || !bootstrapCall(index, inner, pkg.Module.Path+"/internal/httpapi", "LimitPublicIntake") || len(inner.Args) != 2 {
					t.Error("app handler must enter through the typed intake limiter")
					return true
				}
				handler, ok := inner.Args[0].(*ast.Ident)
				if !ok || index.blocked[pkg.TypesInfo.Uses[handler]] {
					t.Error("limited handler must be a stable local")
					return true
				}
				producer, ok := index.targets[pkg.TypesInfo.Uses[handler]].(*ast.CallExpr)
				if !ok {
					t.Error("limited handler must come from the shared router")
					return true
				}
				method, selected := producer.Fun.(*ast.SelectorExpr)
				if !selected || !bootstrapCall(index, producer, pkg.Module.Path+"/internal/httpapi", "Handler") || !isSharedRouter(method.X) {
					t.Error("limited handler must come from the shared router")
				}
			}
		}
		call, ok := node.(*ast.CallExpr)
		if !ok || !bootstrapCall(index, call, pkg.Module.Path+"/internal/httpapi", "Handle") {
			return true
		}
		rootMounts++
		method, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || !isSharedRouter(method.X) {
			t.Error("root mount must use the shared router")
			return true
		}
		if len(call.Args) != 2 {
			t.Error("root mount has unexpected arguments")
			return true
		}
		route, routeOK := call.Args[0].(*ast.BasicLit)
		root, rootOK := call.Args[1].(*ast.SelectorExpr)
		if !routeOK || route.Value != `"/"` || !rootOK {
			t.Error("bootstrap may only mount the configured root handler")
			return true
		}
		selection := pkg.TypesInfo.Selections[root]
		if selection == nil || selection.Obj().Name() != "RootHandler" ||
			types.TypeString(selection.Recv(), func(other *types.Package) string { return other.Path() }) != pkg.PkgPath+".Plan" {
			t.Error("root mount must use bootstrap.Plan.RootHandler")
		}
		return true
	})
	if rootMounts != 1 || handlers != 1 {
		t.Errorf("found %d root mounts and %d app handlers, want one each", rootMounts, handlers)
	}
}

func bootstrapCall(index ingressAliases, call *ast.CallExpr, pkg, name string) bool {
	target := index.resolve(call.Fun)
	return target != nil && target.Pkg() != nil && target.Pkg().Path() == pkg && target.Name() == name
}
