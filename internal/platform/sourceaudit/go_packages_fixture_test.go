package sourceaudit

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/go/packages"
)

type packageLoadKey struct {
	dir      string
	mode     packages.LoadMode
	patterns string
}

type packageLoadResult struct {
	loaded []*packages.Package
	err    error
}

var packageLoadCache = struct {
	sync.Mutex
	entries map[packageLoadKey]*packageLoadResult
}{entries: map[packageLoadKey]*packageLoadResult{}}

// loadTestPackages shares package loads across tests and callers that inspect
// the same module tree.
func loadTestPackages(dir string, mode packages.LoadMode, patterns ...string) ([]*packages.Package, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	key := packageLoadKey{dir: absolute, mode: mode, patterns: strings.Join(patterns, "\x00")}
	packageLoadCache.Lock()
	if result := packageLoadCache.entries[key]; result != nil {
		packageLoadCache.Unlock()
		return result.loaded, result.err
	}
	packageLoadCache.Unlock()
	loaded, loadErr := packages.Load(&packages.Config{Dir: absolute, Mode: mode}, patterns...)
	result := &packageLoadResult{loaded: loaded, err: loadErr}
	packageLoadCache.Lock()
	if existing := packageLoadCache.entries[key]; existing != nil {
		result = existing
	} else {
		packageLoadCache.entries[key] = result
	}
	packageLoadCache.Unlock()
	return result.loaded, result.err
}

type productionGoFixture struct {
	root    string
	module  string
	byPath  map[string]*packages.Package
	netHTTP *packages.Package
}

var (
	productionFixtureOnce sync.Once
	productionFixture     *productionGoFixture
	productionFixtureErr  error
)

func loadProductionGoFixture(t *testing.T) *productionGoFixture {
	t.Helper()
	productionFixtureOnce.Do(func() {
		root, err := filepath.Abs("../../..")
		if err != nil {
			productionFixtureErr = err
			return
		}
		module, err := readModulePath(filepath.Join(root, "go.mod"))
		if err != nil {
			productionFixtureErr = err
			return
		}
		loaded, err := loadTestPackages(root, packages.LoadAllSyntax|packages.NeedModule,
			"./cmd/server", "./internal/bootstrap", "./internal/appmodules/agent", "./internal/httpapi", "net/http")
		if err != nil {
			productionFixtureErr = err
			return
		}
		fixture := &productionGoFixture{root: root, module: module, byPath: map[string]*packages.Package{}}
		for _, pkg := range loaded {
			if pkg == nil {
				continue
			}
			if pkg.PkgPath == "net/http" {
				fixture.netHTTP = pkg
				continue
			}
			if strings.HasPrefix(pkg.PkgPath, module+"/") {
				fixture.byPath[pkg.PkgPath] = pkg
			}
		}
		if fixture.netHTTP == nil {
			productionFixtureErr = fmt.Errorf("net/http package not loaded")
			return
		}
		productionFixture = fixture
	})
	if productionFixtureErr != nil {
		t.Fatalf("load production Go fixture: %v", productionFixtureErr)
	}
	return productionFixture
}

func (f *productionGoFixture) packageByPath(t *testing.T, path string) *packages.Package {
	t.Helper()
	pkg := f.byPath[path]
	if pkg == nil {
		t.Fatalf("package %s not loaded", path)
	}
	if len(pkg.Errors) != 0 {
		t.Fatalf("type check %s: %v", path, pkg.Errors)
	}
	if pkg.Types == nil || pkg.TypesInfo == nil || pkg.Fset == nil {
		t.Fatalf("package %s lacks typed syntax", path)
	}
	return pkg
}

func (f *productionGoFixture) httpPackage(t *testing.T) *packages.Package {
	t.Helper()
	if f.netHTTP == nil || len(f.netHTTP.Errors) != 0 || f.netHTTP.Types == nil {
		t.Fatalf("net/http unavailable: %v", f.netHTTP)
	}
	return f.netHTTP
}

func readModulePath(name string) (string, error) {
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
