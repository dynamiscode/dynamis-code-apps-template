package core

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestSCIMProblemHidesUnexpectedErrors(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/scim/v2/workspace/Users", nil)
	response := httptest.NewRecorder()
	(&handler{}).scimProblem(response, request, errors.New("database unavailable"))
	if response.Code != http.StatusInternalServerError || response.Header().Get("Content-Type") != "application/scim+json" {
		t.Fatalf("SCIM unexpected error = %d, %v", response.Code, response.Header())
	}
	if strings.Contains(response.Body.String(), "database unavailable") || !strings.Contains(response.Body.String(), `"status":"500"`) {
		t.Fatalf("SCIM unexpected error body = %s", response.Body.String())
	}
}

func TestSCIMFilterAcceptsQuotedSpaces(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, `/scim/v2/workspace/Users?filter=externalId%20eq%20%22external%20id%22`, nil)
	field, value, ok := scimFilter(request)
	if !ok || field != "externalId" || value != "external id" {
		t.Fatalf("SCIM filter = %q, %q, %v", field, value, ok)
	}
}

func TestSCIMFilterUsesJSONStringGrammar(t *testing.T) {
	for _, tc := range []struct {
		name, literal, want string
		valid               bool
	}{
		{"escaped slash and surrogate pair", `"customers\/\uD83D\uDE00"`, "customers/😀", true},
		{"empty string", `""`, "", true},
		{"missing string", `null`, "", false},
		{"trailing token", `"customers" true`, "", false},
		{"Go escape", `"customers\x2F"`, "", false},
		{"raw string", "`customers`", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/scim/v2/workspace/Users?filter="+url.QueryEscape("externalId eq "+tc.literal), nil)
			field, value, valid := scimFilter(request)
			if valid != tc.valid || (valid && (field != "externalId" || value != tc.want)) {
				t.Fatalf("SCIM filter = %q, %q, %v; want externalId, %q, %v", field, value, valid, tc.want, tc.valid)
			}
		})
	}
}

func TestDecodeSCIMJSONRejectsTrailingData(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/scim/v2/workspace/Users", strings.NewReader(`{"userName":"person@example.com"} garbage`))
	request.Header.Set("Content-Type", "application/scim+json")
	var input scimUserRequest
	if err := decodeSCIMJSON(request, &input); err == nil {
		t.Fatal("SCIM decoder accepted trailing data")
	}
}

func TestSCIMUserPatchRejectsNullActive(t *testing.T) {
	_, err := scimUserPatch([]scimPatchOperation{{
		Op: "replace", Path: "active", Value: json.RawMessage("null"),
	}})
	if !errors.Is(err, identity.ErrSCIMInvalid) {
		t.Fatalf("SCIM null active error = %v", err)
	}
}

func TestSCIMUserPatchRejectsDuplicateActive(t *testing.T) {
	_, err := scimUserPatch([]scimPatchOperation{
		{Op: "replace", Path: "active", Value: json.RawMessage("false")},
		{Op: "replace", Path: "active", Value: json.RawMessage("true")},
	})
	if !errors.Is(err, identity.ErrSCIMInvalid) {
		t.Fatalf("SCIM duplicate active error = %v", err)
	}
}

func TestSCIMGroupPatchAcceptsFilteredRemoval(t *testing.T) {
	operations, err := scimGroupOperations([]scimPatchOperation{{
		Op: "remove", Path: `members[value eq "external id"]`,
	}})
	if err != nil || len(operations) != 1 || len(operations[0].Members) != 1 || operations[0].Members[0] != "external id" {
		t.Fatalf("SCIM filtered group removal = %+v, %v", operations, err)
	}
}
