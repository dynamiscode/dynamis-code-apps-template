package sourceaudit

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// Diagnostic only: the live root mount inventory is checked separately from
// the downstream leaf handlers, their raw transports and their consumers.
func TestIngressExistingBootstrapMounts(t *testing.T) {
	fixture := loadProductionGoFixture(t)
	pkg := fixture.packageByPath(t, fixture.module+"/internal/bootstrap")
	stats, findings := auditBootstrapIngressPackage(pkg, fixture.module)
	if stats.serveCalls == 0 {
		findings = append(findings, "bootstrap has no explicit HTTP server Serve call")
	}
	if stats.rootMounts == 0 {
		findings = append(findings, "bootstrap has no root handler mount")
	}
	if stats.handlerBindings == 0 {
		findings = append(findings, "bootstrap has no guarded App handler binding")
	}
	if len(findings) != 0 {
		t.Fatalf("unapproved bootstrap ingress:\n%s", strings.Join(findings, "\n"))
	}
}

type bootstrapIngressStats struct {
	serveCalls      int
	rootMounts      int
	handlerBindings int
}

func auditBootstrapIngressPackage(pkg *packages.Package, module string) (bootstrapIngressStats, []string) {
	var stats bootstrapIngressStats
	var findings []string
	if pkg == nil {
		return stats, []string{"nil bootstrap package"}
	}
	if len(pkg.Errors) != 0 {
		return stats, []string{fmt.Sprintf("type check %s: %v", pkg.PkgPath, pkg.Errors)}
	}
	if pkg.Types == nil || pkg.TypesInfo == nil || pkg.Fset == nil {
		return stats, []string{fmt.Sprintf("package %s lacks typed syntax", pkg.PkgPath)}
	}
	modulePath := module
	if modulePath == "" && pkg.Module != nil {
		modulePath = pkg.Module.Path
	}
	info := pkg.TypesInfo
	for _, file := range pkg.Syntax {
		if file == nil {
			continue
		}
		for _, declaration := range file.Decls {
			fnDecl, ok := declaration.(*ast.FuncDecl)
			if !ok || fnDecl.Body == nil {
				continue
			}
			index := indexIngressAliases(fnDecl.Body, info)
			ast.Inspect(fnDecl.Body, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.CallExpr:
					target := index.resolve(n.Fun)
					if target == nil {
						return true
					}
					switch {
					case isHTTPServerServe(target):
						stats.serveCalls++
						if finding := auditBootstrapServe(index, info, pkg, modulePath, n); finding != "" {
							findings = append(findings, finding)
						}
					case isRouterMountMethod(target, modulePath):
						stats.rootMounts++
						if finding := auditBootstrapRootMount(index, info, pkg, modulePath, n); finding != "" {
							findings = append(findings, finding)
						}
					}
				case *ast.CompositeLit:
					bindings, literalFindings := auditAppLiteral(index, info, pkg, modulePath, n)
					stats.handlerBindings += bindings
					findings = append(findings, literalFindings...)
				case *ast.AssignStmt:
					bindings, assignmentFindings := auditAppHandlerAssignment(index, info, pkg, modulePath, n)
					stats.handlerBindings += bindings
					findings = append(findings, assignmentFindings...)
				}
				return true
			})
		}
	}
	return stats, findings
}

func auditBootstrapServe(index ingressAliases, info *types.Info, pkg *packages.Package, module string, call *ast.CallExpr) string {
	position := pkg.Fset.Position(call.Pos())
	method, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return fmt.Sprintf("bootstrap Serve at %s is not a server method call", position)
	}
	producer, ok := resolveIngressValue(index, method.X).(*ast.CallExpr)
	if !ok {
		return fmt.Sprintf("bootstrap Serve receiver at %s is not produced by an approved HTTP server constructor", position)
	}
	constructor := index.resolve(producer.Fun)
	if !isHTTPServerConstructor(constructor, module) {
		return fmt.Sprintf("bootstrap Serve receiver at %s is not produced by an approved HTTP server constructor", position)
	}
	for _, argument := range producer.Args {
		if isAppHandlerExpression(index, info, pkg, argument) {
			return ""
		}
	}
	return fmt.Sprintf("bootstrap Serve receiver at %s is not constructed with the App handler", position)
}

func auditBootstrapRootMount(index ingressAliases, info *types.Info, pkg *packages.Package, module string, call *ast.CallExpr) string {
	position := pkg.Fset.Position(call.Pos())
	method, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || !isSharedRouterExpression(index, info, method.X, module) {
		return fmt.Sprintf("bootstrap root mount at %s does not use the shared router", position)
	}
	routeFound, handlerFound := false, false
	for _, argument := range call.Args {
		resolved := resolveIngressValue(index, argument)
		if route, ok := constantStringValue(info, resolved); ok {
			routeFound = true
			if route != "/" {
				return fmt.Sprintf("bootstrap root mount at %s mounts %q instead of /", position, route)
			}
			continue
		}
		if isPlanHandlerExpression(index, info, pkg, argument) {
			handlerFound = true
		}
	}
	if !routeFound {
		return fmt.Sprintf("bootstrap root mount at %s has no constant route", position)
	}
	if !handlerFound {
		return fmt.Sprintf("bootstrap root mount at %s does not mount Plan.RootHandler", position)
	}
	return ""
}

func auditAppLiteral(index ingressAliases, info *types.Info, pkg *packages.Package, module string, literal *ast.CompositeLit) (int, []string) {
	typ := info.TypeOf(literal)
	if !isNamedTypeInPackage(typ, pkg.PkgPath, "App") {
		return 0, nil
	}
	named, ok := dereferenceNamed(typ)
	if !ok {
		return 0, nil
	}
	structType, ok := named.Underlying().(*types.Struct)
	if !ok {
		return 0, nil
	}
	bindings := 0
	var findings []string
	for i := range structType.NumFields() {
		field := structType.Field(i)
		if !isHTTPHandlerType(field.Type()) {
			continue
		}
		value, found := compositeFieldValue(literal, structType, i, field.Name())
		if !found {
			continue
		}
		bindings++
		if !approvedHandlerPipeline(index, info, pkg, module, value, 24) {
			findings = append(findings, fmt.Sprintf("App handler at %s does not pass through the approved guard pipeline",
				pkg.Fset.Position(literal.Pos())))
		}
	}
	return bindings, findings
}

func auditAppHandlerAssignment(index ingressAliases, info *types.Info, pkg *packages.Package, module string, assign *ast.AssignStmt) (int, []string) {
	if len(assign.Lhs) != len(assign.Rhs) {
		return 0, nil
	}
	bindings := 0
	var findings []string
	for i, lhs := range assign.Lhs {
		if !isAppHandlerSelector(info, pkg, lhs) {
			continue
		}
		bindings++
		if !approvedHandlerPipeline(index, info, pkg, module, assign.Rhs[i], 24) {
			findings = append(findings, fmt.Sprintf("App handler assignment at %s does not pass through the approved guard pipeline",
				pkg.Fset.Position(assign.Pos())))
		}
	}
	return bindings, findings
}

func compositeFieldValue(literal *ast.CompositeLit, structType *types.Struct, fieldIndex int, fieldName string) (ast.Expr, bool) {
	for i, element := range literal.Elts {
		if entry, ok := element.(*ast.KeyValueExpr); ok {
			if key, ok := entry.Key.(*ast.Ident); ok && key.Name == fieldName {
				return entry.Value, true
			}
			continue
		}
		if i == fieldIndex {
			return element, true
		}
	}
	return nil, false
}

func approvedHandlerPipeline(index ingressAliases, info *types.Info, pkg *packages.Package, module string, expr ast.Expr, remaining int) bool {
	if remaining <= 0 {
		return false
	}
	expr = resolveIngressValue(index, expr)
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := index.resolve(call.Fun)
	if fn == nil {
		return false
	}
	if isSharedRouterHandlerMethod(fn, module) {
		method, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		return ok && isSharedRouterExpression(index, info, method.X, module)
	}
	if !isTelemetryWrapper(fn, module) && !isIntakeLimitWrapper(fn, module) && !isLocalGuardWrapper(fn, pkg.PkgPath) {
		return false
	}
	for _, argument := range call.Args {
		if !isHTTPHandlerType(info.TypeOf(argument)) {
			continue
		}
		if approvedHandlerPipeline(index, info, pkg, module, argument, remaining-1) {
			return true
		}
	}
	return false
}

func isAppHandlerExpression(index ingressAliases, info *types.Info, pkg *packages.Package, expr ast.Expr) bool {
	return isAppHandlerSelector(info, pkg, resolveIngressValue(index, expr))
}

func isAppHandlerSelector(info *types.Info, pkg *packages.Package, expr ast.Expr) bool {
	selector, ok := ast.Unparen(expr).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	selection := info.Selections[selector]
	if selection == nil || selection.Kind() != types.FieldVal {
		return false
	}
	return isNamedTypeInPackage(selection.Recv(), pkg.PkgPath, "App") &&
		isHTTPHandlerType(selection.Obj().Type())
}

func isPlanHandlerExpression(index ingressAliases, info *types.Info, pkg *packages.Package, expr ast.Expr) bool {
	selector, ok := ast.Unparen(resolveIngressValue(index, expr)).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	selection := info.Selections[selector]
	if selection == nil || selection.Kind() != types.FieldVal {
		return false
	}
	return isNamedTypeInPackage(selection.Recv(), pkg.PkgPath, "Plan") &&
		isHTTPHandlerType(selection.Obj().Type())
}

func isSharedRouterExpression(index ingressAliases, info *types.Info, expr ast.Expr, module string) bool {
	selector, ok := ast.Unparen(resolveIngressValue(index, expr)).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	selection := info.Selections[selector]
	if selection == nil || selection.Kind() != types.FieldVal {
		return false
	}
	if !isRouterType(selection.Obj().Type(), module) ||
		!isNamedTypeInPackage(selection.Recv(), module+"/internal/appmodules/base", "Services") {
		return false
	}
	call, ok := resolveIngressValue(index, selector.X).(*ast.CallExpr)
	if !ok {
		return false
	}
	return isBaseServicesConstructor(index.resolve(call.Fun), module)
}

func isBaseServicesConstructor(fn *types.Func, module string) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != module+"/internal/appmodules/base" {
		return false
	}
	signature := fn.Signature()
	if signature.Recv() != nil || signature.Results().Len() != 1 {
		return false
	}
	return isNamedTypeInPackage(signature.Results().At(0).Type(), module+"/internal/appmodules/base", "Services")
}

func isHTTPServerConstructor(fn *types.Func, module string) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != module+"/internal/httpapi" {
		return false
	}
	signature := fn.Signature()
	if signature.Recv() != nil || signature.Results().Len() != 1 {
		return false
	}
	pointer, ok := signature.Results().At(0).Type().(*types.Pointer)
	return ok && isNamedTypeInPackage(pointer.Elem(), "net/http", "Server")
}

func isHTTPServerServe(fn *types.Func) bool {
	return fn != nil && fn.FullName() == "(*net/http.Server).Serve"
}

func isSharedRouterHandlerMethod(fn *types.Func, module string) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != module+"/internal/httpapi" {
		return false
	}
	signature := fn.Signature()
	if signature.Recv() == nil || !isRouterType(signature.Recv().Type(), module) {
		return false
	}
	return signature.Results().Len() == 1 && isHTTPHandlerType(signature.Results().At(0).Type())
}

func isRouterMountMethod(fn *types.Func, module string) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != module+"/internal/httpapi" {
		return false
	}
	signature := fn.Signature()
	if signature.Recv() == nil || !isRouterType(signature.Recv().Type(), module) {
		return false
	}
	hasRoute, hasHandler := false, false
	for i := range signature.Params().Len() {
		typ := signature.Params().At(i).Type()
		if basic, ok := typ.Underlying().(*types.Basic); ok && basic.Kind() == types.String {
			hasRoute = true
		}
		if isHTTPHandlerType(typ) {
			hasHandler = true
		}
	}
	return hasRoute && hasHandler
}

func isTelemetryWrapper(fn *types.Func, module string) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != module+"/internal/platform/telemetry" {
		return false
	}
	return wrapperReturnsHandler(fn) &&
		signatureHasParam(fn.Signature(), isHTTPHandlerType)
}

func isIntakeLimitWrapper(fn *types.Func, module string) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != module+"/internal/httpapi" {
		return false
	}
	return wrapperReturnsHandler(fn) &&
		signatureHasParam(fn.Signature(), isHTTPHandlerType) &&
		signatureHasParam(fn.Signature(), isIntegerType)
}

func isLocalGuardWrapper(fn *types.Func, packagePath string) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != packagePath {
		return false
	}
	return wrapperReturnsHandler(fn) &&
		signatureHasParam(fn.Signature(), isHTTPHandlerType) &&
		signatureHasParam(fn.Signature(), isBooleanType)
}

func wrapperReturnsHandler(fn *types.Func) bool {
	signature := fn.Signature()
	if signature.Recv() != nil || signature.Results().Len() != 1 {
		return false
	}
	return isHTTPHandlerType(signature.Results().At(0).Type())
}

func signatureHasParam(signature *types.Signature, matches func(types.Type) bool) bool {
	for i := range signature.Params().Len() {
		if matches(signature.Params().At(i).Type()) {
			return true
		}
	}
	return false
}

func isIntegerType(typ types.Type) bool {
	basic, ok := typ.Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsInteger != 0
}

func isBooleanType(typ types.Type) bool {
	basic, ok := typ.Underlying().(*types.Basic)
	return ok && basic.Kind() == types.Bool
}

func constantStringValue(info *types.Info, expr ast.Expr) (string, bool) {
	if info == nil || expr == nil {
		return "", false
	}
	value := info.Types[expr].Value
	if value == nil || value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(value), true
}

func resolveIngressValue(index ingressAliases, expr ast.Expr) ast.Expr {
	seen := map[types.Object]bool{}
	for {
		expr = ast.Unparen(expr)
		identifier, ok := expr.(*ast.Ident)
		if !ok {
			return expr
		}
		object := index.info.ObjectOf(identifier)
		target := index.targets[object]
		if object == nil || target == nil || index.blocked[object] || seen[object] {
			return expr
		}
		seen[object] = true
		expr = target
	}
}

func bootstrapCall(index ingressAliases, call *ast.CallExpr, pkg, name string) bool {
	target := index.resolve(call.Fun)
	return target != nil && target.Pkg() != nil && target.Pkg().Path() == pkg && target.Name() == name
}
