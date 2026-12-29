package api

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestComposeIncludesOnlySelectedModules(t *testing.T) {
	raw, err := Compose("core")
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths      map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	if _, ok := document.Paths["/api/v1/auth/login"]; !ok {
		t.Fatal("core login route missing")
	}
	if _, ok := document.Paths["/api/v1/workspaces/{workspaceId}/files"]; ok {
		t.Fatal("unselected files route present")
	}
	for name := range document.Components.Schemas {
		if strings.Contains(strings.ToLower(name), "file") {
			t.Fatalf("unselected files schema %q present", name)
		}
	}
}
func TestComposeAllModulesMatchesGeneratedOpenAPI(t *testing.T) {
	raw, err := Compose("core", "files", "clients", "catalog", "transactions")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.TrimSpace(raw), bytes.TrimSpace(OpenAPI)) {
		t.Fatal("composed modules differ from generated root OpenAPI")
	}
}

func TestSchedulingAPIRequiresCatalogAndCompositeSelection(t *testing.T) {
	const bookings = "/api/v1/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings"
	const engagement = "/api/v1/workspaces/{workspaceId}/scheduling/bookings/{bookingId}/engagement"
	readPaths := func(modules ...string) map[string]json.RawMessage {
		t.Helper()
		raw, err := Compose(modules...)
		if err != nil {
			t.Fatal(err)
		}
		var document struct {
			Paths map[string]json.RawMessage `json:"paths"`
		}
		if err := json.Unmarshal(raw, &document); err != nil {
			t.Fatal(err)
		}
		return document.Paths
	}
	if _, ok := readPaths("core")[bookings]; ok {
		t.Fatal("booking operations are still in Core")
	}
	if _, ok := readPaths("catalog")[bookings]; ok {
		t.Fatal("Catalog alone advertises booking operations that require Clients+Catalog")
	}
	if _, ok := readPaths("clients")[engagement]; ok {
		t.Fatal("Clients alone includes the Catalog-dependent engagement route")
	}
	if _, ok := readPaths("catalog")[engagement]; ok {
		t.Fatal("Catalog alone includes the Clients-dependent engagement route")
	}
	composite := readPaths("clients", "catalog")
	if _, ok := composite[engagement]; !ok {
		t.Fatal("Clients+Catalog composition missing the scheduling engagement route")
	}
	var collection struct {
		Post struct {
			Responses map[string]struct {
				Content map[string]struct {
					Schema struct {
						Ref string `json:"$ref"`
					}
				}
			}
		}
	}
	if err := json.Unmarshal(composite[bookings], &collection); err != nil {
		t.Fatal(err)
	}
	if got := collection.Post.Responses["201"].Content["application/json"].Schema.Ref; got != "#/components/schemas/SchedulingBooking" {
		t.Fatalf("Clients+Catalog booking creation response schema = %q", got)
	}
	if _, ok := collection.Post.Responses["204"]; ok {
		t.Fatal("Clients+Catalog booking creation advertises bodyless success")
	}
}

func TestRoleCatalogBelongsToCore(t *testing.T) {
	const path = "/api/v1/workspaces/{workspaceId}/roles/catalog"
	readDocument := func(modules ...string) struct {
		Paths      map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	} {
		t.Helper()
		raw, err := Compose(modules...)
		if err != nil {
			t.Fatal(err)
		}
		var document struct {
			Paths      map[string]json.RawMessage `json:"paths"`
			Components struct {
				Schemas map[string]json.RawMessage `json:"schemas"`
			} `json:"components"`
		}
		if err := json.Unmarshal(raw, &document); err != nil {
			t.Fatal(err)
		}
		return document
	}
	core := readDocument("core")
	if _, ok := core.Paths[path]; !ok {
		t.Fatal("Core composition is missing the role catalog route")
	}
	if _, ok := core.Components.Schemas["RoleCatalogEntry"]; !ok {
		t.Fatal("Core composition is missing RoleCatalogEntry")
	}
	catalog := readDocument("catalog")
	if _, ok := catalog.Paths[path]; ok {
		t.Fatal("Catalog composition contains the Core role catalog route")
	}
	if _, ok := catalog.Components.Schemas["RoleCatalogEntry"]; ok {
		t.Fatal("Catalog composition contains the Core RoleCatalogEntry schema")
	}
}
