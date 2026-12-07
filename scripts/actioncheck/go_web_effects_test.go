package actioncheck

import (
	"go/ast"
	"go/constant"
	"go/types"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// Output protocols are separate review roles. This diagnostic checks the
// inventory of direct raw-output calls in the web package. It is not proof
// that unrecognized calls, other packages or indirect output are safe.
func TestWebRawEffectInventory(t *testing.T) {
	found, err := packages.Load(&packages.Config{
		Dir: "../..", Mode: packages.NeedName | packages.NeedSyntax | packages.NeedTypes |
			packages.NeedTypesInfo | packages.NeedCompiledGoFiles,
	}, "./internal/web", "net/http")
	if err != nil || len(found) != 2 {
		t.Fatalf("load raw effect inventory: %v", err)
	}
	var web *packages.Package
	var writer *types.Interface
	for _, pkg := range found {
		if len(pkg.Errors) != 0 {
			t.Fatalf("type check %s: %v", pkg.PkgPath, pkg.Errors)
		}
		if pkg.PkgPath == "net/http" {
			writer = pkg.Types.Scope().Lookup("ResponseWriter").Type().Underlying().(*types.Interface)
		} else {
			web = pkg
		}
	}
	if web == nil || writer == nil {
		t.Fatal("missing package or HTTP writer capability")
	}
	// Fixed producers only. Files and client stream code are profile-prunable.
	want := map[string]map[string]int{
		"files.go:fileDownload":                         {"io.Copy": 1},
		"files_operations.go:browserFileOperation":      {"encoding/json.NewEncoder": 4},
		"files_operations.go:browserFileOperationError": {"encoding/json.NewEncoder": 1},
		"engagement_notes.go:previewEngagementNotes":    {"writer.Write": 1}, // Goldmark renders HTML without raw HTML or unsafe links.
		"management.go:exportWorkspace":                 {"writer.Write": 1},
		"handler.go:serveChangeStream":                  {"fmt.Fprint": 2, "encoding/json.NewEncoder": 1},
		"transactions.go:transactionsClientOptions":     {"encoding/json.NewEncoder": 1}, // Authenticated client search returns JSON, not HTML.
		"notifications.go:notificationEvents":           {"fmt.Fprint": 3},
		"notifications.go:sendNotifications":            {"fmt.Fprint": 1, "fmt.Fprintf": 2},
		"clients_events.go:sendClientChanges":           {"fmt.Fprint": 1, "fmt.Fprintf": 2},
	}
	const closeFrame = "event: close\ndata: {\"reason\":\"lifetime\"}\n\n"
	const heartbeatFrame = ": heartbeat\n\n"
	const resyncFrame = "event: resync\ndata: {\"reason\":\"cursor\"}\n\n"
	const idFrame = "id: %s\n"
	formats := map[string][]string{
		"handler.go:serveChangeStream": {closeFrame, heartbeatFrame},
		"notifications.go:notificationEvents": {
			`{"type":"urn:dynamis-code:problem:stream-limit","title":"Too Many Requests","status":429,"code":"stream-limit"}`,
			closeFrame, heartbeatFrame,
		},
		"notifications.go:sendNotifications":  {idFrame, resyncFrame, "id: %s\nevent: notification.created\ndata: %s\n\n"},
		"clients_events.go:sendClientChanges": {idFrame, resyncFrame, "id: %s\nevent: client.changed\ndata: %s\n\n"},
	}
	streamTypes := map[string]map[string]bool{
		"handler.go:serveChangeStream":        {"application/problem+json": true, "text/event-stream": true},
		"notifications.go:notificationEvents": {"application/problem+json": true, "text/event-stream": true},
		"notifications.go:sendNotifications":  {},
		"clients_events.go:sendClientChanges": {},
	}
	for i, source := range web.Syntax {
		path := filepath.Base(web.CompiledGoFiles[i])
		if strings.HasSuffix(path, "_templ.go") {
			continue
		}
		for _, declaration := range source.Decls {
			owner, ok := declaration.(*ast.FuncDecl)
			if !ok {
				continue
			}
			key := path + ":" + owner.Name.Name
			index := indexIngressAliases(owner.Body, web.TypesInfo)
			knownEncoders := map[*ast.CallExpr]bool{}
			knownHeaders := map[*ast.CallExpr]bool{}
			ast.Inspect(owner.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				effect := rawWebEffect(call, index, writer)
				if media, stream := streamTypes[key]; stream {
					if header := checkStreamHeader(t, web, index, writer, call, media); header != nil {
						knownHeaders[header] = true
					}
					if writerHeaderCall(call, web.TypesInfo, writer) && !knownHeaders[call] {
						t.Errorf("unreviewed stream header capability use in %s at %s", key, web.Fset.Position(call.Pos()))
					}
				}
				if key == "handler.go:serveChangeStream" || key == "transactions.go:transactionsClientOptions" ||
					key == "files_operations.go:browserFileOperation" || key == "files_operations.go:browserFileOperationError" {
					selector, _ := ast.Unparen(call.Fun).(*ast.SelectorExpr)
					if method := index.resolve(call.Fun); selector != nil && method != nil && method.FullName() == "(*encoding/json.Encoder).Encode" {
						if encoder, ok := ast.Unparen(selector.X).(*ast.CallExpr); ok &&
							rawWebEffect(encoder, index, writer) == "encoding/json.NewEncoder" && len(call.Args) == 1 &&
							(key == "handler.go:serveChangeStream" && matchesFixedWireJSON(call.Args[0], web.TypesInfo, map[string]string{
								"type": `"urn:dynamis-code:problem:stream-limit"`, "title": `"Too Many Requests"`,
								"status": "429", "detail": `"The realtime connection limit was reached."`, "code": `"stream-limit"`,
							}) || key == "transactions.go:transactionsClientOptions" && matchesClientOptionsJSON(call.Args[0], web.TypesInfo) ||
								matchesBrowserFileJSON(key, call.Args[0], web.TypesInfo, strings.TrimSuffix(web.PkgPath, "/web")+"/files")) {
							knownEncoders[encoder] = true
						}
					}
				}
				if effect == "encoding/json.NewEncoder" && !knownEncoders[call] {
					t.Errorf("unknown encoding/json sink data in %s at %s", key, web.Fset.Position(call.Pos()))
				}
				if effect == "fmt.Fprint" || effect == "fmt.Fprintf" {
					matched := false
					for i, format := range formats[key] {
						if len(call.Args) == 2+strings.Count(format, "%s") &&
							matchesWireLiteral(call.Args[1], web.TypesInfo, format) {
							formats[key] = append(formats[key][:i], formats[key][i+1:]...)
							matched = true
							break
						}
					}
					if !matched {
						t.Errorf("unapproved wire framing in %s at %s", key, web.Fset.Position(call.Pos()))
					}
					if matched && len(call.Args) == 4 {
						payloadPackage, payloadType := web.PkgPath, "notificationEvent"
						if key == "clients_events.go:sendClientChanges" {
							payloadPackage = strings.TrimSuffix(web.PkgPath, "/web") + "/clients"
							payloadType = "Change"
						}
						if !matchesWireMarshal(call.Args[3], owner.Body, index, payloadPackage, payloadType) {
							t.Errorf("unapproved JSON event producer in %s at %s", key, web.Fset.Position(call.Pos()))
						}
					}
				}
				if effect != "" {
					remaining := want[key][effect]
					if remaining == 0 {
						t.Errorf("unreviewed direct web effect %q in %s", effect, key)
					} else {
						want[key][effect] = remaining - 1
					}
				}
				return true
			})
			if len(formats[key]) != 0 {
				t.Errorf("missing reviewed wire format(s) in %s", key)
			}
			if len(streamTypes[key]) != 0 {
				t.Errorf("missing reviewed stream MIME declaration(s) in %s", key)
			}
			for effect, remaining := range want[key] {
				if remaining > 0 {
					t.Errorf("missing expected direct web effect %q in %s", effect, key)
				}
			}
		}
	}
}

// matchesBrowserFileJSON permits only the reviewed browser upload response shapes.
func matchesBrowserFileJSON(key string, expr ast.Expr, info *types.Info, filesPath string) bool {
	literal, ok := ast.Unparen(expr).(*ast.CompositeLit)
	if !ok {
		return false
	}
	if len(literal.Elts) == 1 {
		entry, ok := literal.Elts[0].(*ast.KeyValueExpr)
		if !ok {
			return false
		}
		switch {
		case key == "files_operations.go:browserFileOperation" &&
			types.Identical(info.TypeOf(literal), types.NewMap(types.Typ[types.String], types.Universe.Lookup("any").Type())):
			value, ok := ast.Unparen(entry.Value).(*ast.Ident)
			return matchesWireLiteral(entry.Key, info, "id") && ok && info.Uses[value] == types.Universe.Lookup("nil")
		case key == "files_operations.go:browserFileOperation" &&
			types.Identical(info.TypeOf(literal), types.NewMap(types.Typ[types.String], types.Typ[types.Bool])):
			value := info.Types[entry.Value].Value
			return matchesWireLiteral(entry.Key, info, "acknowledged") && value != nil && value.Kind() == constant.Bool && constant.BoolVal(value)
		case key == "files_operations.go:browserFileOperationError" &&
			types.Identical(info.TypeOf(literal), types.NewMap(types.Typ[types.String], types.Typ[types.String])):
			return matchesWireLiteral(entry.Key, info, "error") && types.Identical(info.TypeOf(entry.Value), types.Typ[types.String])
		}
		return false
	}
	if key != "files_operations.go:browserFileOperation" || len(literal.Elts) != 2 {
		return false
	}
	response, ok := info.TypeOf(literal).(*types.Struct)
	if !ok || response.NumFields() != 2 ||
		response.Field(0).Name() != "ID" || response.Tag(0) != `json:"id"` ||
		!namedTypeIs(response.Field(0).Type(), filesPath, "FileID") ||
		response.Field(1).Name() != "UploadStatus" || !response.Field(1).Embedded() || response.Tag(1) != "" ||
		!namedTypeIs(response.Field(1).Type(), filesPath, "UploadStatus") {
		return false
	}
	status := types.Unalias(response.Field(1).Type()).(*types.Named)
	fields, ok := status.Underlying().(*types.Struct)
	return status.NumMethods() == 0 && ok && fields.NumFields() == 2 &&
		fields.Field(0).Name() == "State" && fields.Tag(0) == `json:"state"` && types.Identical(fields.Field(0).Type(), types.Typ[types.String]) &&
		fields.Field(1).Name() == "CleanupPending" && fields.Tag(1) == `json:"cleanupPending"` && types.Identical(fields.Field(1).Type(), types.Typ[types.Bool])
}

// matchesClientOptionsJSON confines the reviewed endpoint to its plain JSON response shape.
func matchesClientOptionsJSON(expr ast.Expr, info *types.Info) bool {
	literal, ok := ast.Unparen(expr).(*ast.CompositeLit)
	if !ok || len(literal.Elts) != 3 {
		return false
	}
	response, ok := info.TypeOf(literal).(*types.Struct)
	if !ok || response.NumFields() != 3 {
		return false
	}
	options, ok := response.Field(0).Type().(*types.Slice)
	if !ok {
		return false
	}
	option, ok := options.Elem().(*types.Named)
	if !ok || option.Obj().Name() != "option" || option.NumMethods() != 0 {
		return false
	}
	fields, ok := option.Underlying().(*types.Struct)
	if !ok || fields.NumFields() != 2 {
		return false
	}
	return response.Field(0).Name() == "Options" && response.Tag(0) == `json:"options"` &&
		response.Field(1).Name() == "Page" && response.Tag(1) == `json:"page"` && types.Identical(response.Field(1).Type(), types.Typ[types.Int]) &&
		response.Field(2).Name() == "Total" && response.Tag(2) == `json:"total"` && types.Identical(response.Field(2).Type(), types.Typ[types.Int]) &&
		fields.Field(0).Name() == "Value" && fields.Tag(0) == `json:"value"` && types.Identical(fields.Field(0).Type(), types.Typ[types.String]) &&
		fields.Field(1).Name() == "Label" && fields.Tag(1) == `json:"label"` && types.Identical(fields.Field(1).Type(), types.Typ[types.String])
}

func checkStreamHeader(t *testing.T, web *packages.Package, index ingressAliases, writer *types.Interface, call *ast.CallExpr, want map[string]bool) *ast.CallExpr {
	t.Helper()
	selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	method := index.resolve(call.Fun)
	if !ok || method == nil || method.FullName() != "(net/http.Header).Set" || len(call.Args) != 2 {
		return nil
	}
	header, ok := ast.Unparen(selector.X).(*ast.CallExpr)
	if !ok || !writerHeaderCall(header, web.TypesInfo, writer) {
		t.Errorf("unreviewed header destination at %s", web.Fset.Position(call.Pos()))
		return nil
	}
	key := web.TypesInfo.Types[call.Args[0]].Value
	if key == nil || key.Kind() != constant.String {
		t.Errorf("unreviewed dynamic stream header at %s", web.Fset.Position(call.Pos()))
		return nil
	}
	name := strings.ToLower(constant.StringVal(key))
	if name != "content-type" {
		expected := map[string]string{"retry-after": "30", "cache-control": "no-store", "x-accel-buffering": "no"}
		if approved, ok := expected[name]; !ok || !matchesWireLiteral(call.Args[1], web.TypesInfo, approved) {
			t.Errorf("unreviewed stream metadata %q at %s", name, web.Fset.Position(call.Pos()))
			return nil
		}
		return header
	}
	for media := range want {
		if matchesWireLiteral(call.Args[1], web.TypesInfo, media) {
			delete(want, media)
			return header
		}
	}
	t.Errorf("unreviewed stream MIME declaration at %s", web.Fset.Position(call.Pos()))
	return nil
}

func writerHeaderCall(call *ast.CallExpr, info *types.Info, writer *types.Interface) bool {
	receiver, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	selection := info.Selections[receiver]
	return selection != nil && selection.Kind() == types.MethodVal && selection.Obj().Name() == "Header" &&
		types.Implements(selection.Recv(), writer)
}

func rawWebEffect(call *ast.CallExpr, index ingressAliases, writer *types.Interface) string {
	info := index.info
	if node, ok := call.Fun.(*ast.SelectorExpr); ok {
		if selection := info.Selections[node]; selection != nil && node.Sel.Name == "Write" && types.Implements(selection.Recv(), writer) {
			return "writer.Write"
		}
	}
	fn := index.resolve(call.Fun)
	if fn == nil || fn.Pkg() == nil {
		return ""
	}
	name := fn.Pkg().Path() + "." + fn.Name()
	switch name {
	case "fmt.Fprint", "fmt.Fprintf", "fmt.Fprintln", "io.Copy", "io.CopyBuffer", "io.WriteString", "encoding/json.NewEncoder":
		if len(call.Args) != 0 && types.Implements(info.TypeOf(call.Args[0]), writer) {
			return name
		}
	}
	return ""
}
