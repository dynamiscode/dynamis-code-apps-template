package sourceaudit

import (
	"go/ast"
	"go/constant"
	"go/types"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestIngressExistingAgentMounts(t *testing.T) {
	found, err := packages.Load(&packages.Config{
		Dir: "../../..", Mode: packages.NeedName | packages.NeedSyntax | packages.NeedTypes |
			packages.NeedTypesInfo | packages.NeedModule,
	}, "./internal/appmodules/agent")
	if err != nil || len(found) != 1 || found[0].Module == nil || len(found[0].Errors) != 0 {
		t.Fatalf("load agent registration: %v", err)
	}
	pkg := found[0]
	for _, file := range pkg.Syntax {
		for _, node := range file.Decls {
			fn, ok := node.(*ast.FuncDecl)
			if ok && fn.Name.Name == "Register" && fn.Recv == nil {
				checkAgentMounts(t, pkg, fn)
				return
			}
		}
	}
	t.Fatal("agent.Register missing")
}

func checkAgentMounts(t *testing.T, pkg *packages.Package, fn *ast.FuncDecl) {
	t.Helper()
	info := pkg.TypesInfo
	index := indexIngressAliases(fn.Body, info)
	want := map[string]string{
		"/mcp": "NewHandler",
		"/.well-known/oauth-protected-resource/mcp": "NewProtectedResourceMetadataHandler",
		"/oauth/token":    "NewOAuthTokenEndpoint",
		"/oauth/revoke":   "NewOAuthRevocationEndpoint",
		"/oauth/register": "NewOAuthRegistrationEndpoint",
		"/.well-known/oauth-authorization-server": "NewAuthorizationServerMetadataHandler",
	}
	check := func(path ast.Expr, producer ast.Expr) {
		value := info.Types[path].Value
		if value == nil || value.Kind() != constant.String {
			t.Error("agent route path is not a constant")
			return
		}
		route := constant.StringVal(value)
		name, ok := want[route]
		if !ok {
			t.Errorf("unapproved or duplicate agent route %q", route)
			return
		}
		if id, ok := producer.(*ast.Ident); ok && !index.blocked[info.Uses[id]] {
			producer = index.targets[info.Uses[id]]
		}
		call, ok := producer.(*ast.CallExpr)
		if !ok || !bootstrapCall(index, call, pkg.Module.Path+"/internal/mcpserver", name) {
			t.Errorf("agent route %q missing checked producer %s", route, name)
			return
		}
		delete(want, route)
	}
	mounts := 0
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if ok && bootstrapCall(index, call, pkg.Module.Path+"/internal/httpapi", "Handle") {
			mounts++
			method, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || len(call.Args) != 2 {
				t.Error("agent route does not use the shared router")
				return true
			}
			router, ok := method.X.(*ast.Ident)
			if !ok || index.blocked[info.Uses[router]] {
				t.Error("agent router is not a stable local")
				return true
			}
			origin, ok := index.targets[info.Uses[router]].(*ast.SelectorExpr)
			if !ok {
				t.Error("agent route must use shared.Router")
				return true
			}
			shared, ok := origin.X.(*ast.Ident)
			selection := info.Selections[origin]
			if !ok || info.Uses[shared] != info.Defs[fn.Type.Params.List[0].Names[0]] ||
				selection == nil || selection.Obj().Name() != "Router" ||
				types.TypeString(selection.Recv(), func(other *types.Package) string { return other.Path() }) != "*"+pkg.Module.Path+"/internal/appmodules/base.Services" {
				t.Error("agent route must use shared.Router")
			}
			if path, dynamic := call.Args[0].(*ast.SelectorExpr); dynamic && info.Types[path].Value == nil {
				handler, ok := call.Args[1].(*ast.SelectorExpr)
				pathID, pathOK := path.X.(*ast.Ident)
				if !ok || !pathOK || path.Sel.Name != "path" || handler.Sel.Name != "handler" {
					t.Error("dynamic agent route must use a route pair")
					return true
				}
				handlerID, handlerOK := handler.X.(*ast.Ident)
				if !handlerOK || info.Uses[pathID] != info.Uses[handlerID] {
					t.Error("dynamic agent route path and handler must share their source")
					return true
				}
				found := false
				ast.Inspect(fn.Body, func(node ast.Node) bool {
					loop, ok := node.(*ast.RangeStmt)
					if !ok {
						return true
					}
					value, valid := loop.Value.(*ast.Ident)
					if !valid || info.ObjectOf(pathID) != info.ObjectOf(value) {
						return true
					}
					list, ok := loop.X.(*ast.CompositeLit)
					if !ok {
						t.Error("dynamic agent routes must come from a literal list")
						return true
					}
					found = true
					for _, item := range list.Elts {
						entry, ok := item.(*ast.CompositeLit)
						if !ok || len(entry.Elts) != 2 {
							t.Error("invalid agent route entry")
							continue
						}
						p, pok := entry.Elts[0].(*ast.KeyValueExpr)
						h, hok := entry.Elts[1].(*ast.KeyValueExpr)
						if !pok || !hok {
							t.Error("invalid agent route pair")
							continue
						}
						pk, pok := p.Key.(*ast.Ident)
						hk, hok := h.Key.(*ast.Ident)
						if !pok || !hok || pk.Name != "path" || hk.Name != "handler" {
							t.Error("invalid agent route fields")
							continue
						}
						check(p.Value, h.Value)
					}
					return true
				})
				if !found {
					t.Error("dynamic agent route has no matching literal source")
				}
				return true
			}
			check(call.Args[0], call.Args[1])
		}
		return true
	})
	if mounts != 4 || len(want) != 0 {
		t.Errorf("agent routes: %d registration sites, missing %v", mounts, want)
	}
}
