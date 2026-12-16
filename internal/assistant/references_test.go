package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type fakeReferenceResolver struct {
	mu     sync.Mutex
	revoke bool
	calls  [][]ReferenceInput
}

func (f *fakeReferenceResolver) Resolve(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, refs []ReferenceInput) ([]ResolvedReference, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, append([]ReferenceInput(nil), refs...))
	out := make([]ResolvedReference, 0, len(refs))
	for _, ref := range refs {
		if f.revoke {
			out = append(out, ResolvedReference{Kind: ref.Kind, Type: ref.Type})
			continue
		}
		resolved := ResolvedReference{Kind: ref.Kind, Type: ref.Type, Available: true}
		switch ref.Type {
		case ReferenceTypeClient:
			resolved.Label = "Acme Ltd"
			resolved.Summary = "Client"
			if ref.ID == "second" {
				resolved.Label = "Beta Corp"
			}
			resolved.Context = json.RawMessage(`{"recordType":"client","label":"Acme Ltd"}`)
		case ReferenceTypeClients:
			resolved.Label = "Clients · search “acme”"
			resolved.Summary = "2 matching clients"
			resolved.Query = "q=acme"
			resolved.Context = json.RawMessage(`{"query":"q=acme","total":2}`)
		}
		out = append(out, resolved)
	}
	return out, nil
}

func (f *fakeReferenceResolver) setRevoked(value bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoke = value
}

func TestSendStoresCompactReferencesAndResolvesForViewAndWorker(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	resolver := &fakeReferenceResolver{}
	f.service.SetReferenceResolver(resolver)

	refs := []ReferenceInput{
		{Kind: ReferenceKindRecord, Type: ReferenceTypeClient, ID: "client-one"},
		{Kind: ReferenceKindRecord, Type: ReferenceTypeClient, ID: "second"},
		{Kind: ReferenceKindList, Type: ReferenceTypeClients, Query: "q=acme&page=2"},
	}
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0,
		SendInput{Content: "Compare these", ClientRequestID: "refs-send-1", References: refs}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Messages) != 2 || len(view.Messages[0].References) != 3 {
		t.Fatalf("message references = %+v", view.Messages)
	}
	gotLabels := []string{}
	for _, reference := range view.Messages[0].References {
		if !reference.Available || reference.Label == "" || reference.Summary == "" {
			t.Fatalf("available view reference = %+v", reference)
		}
		gotLabels = append(gotLabels, reference.Label)
	}
	if strings.Join(gotLabels, "|") != "Acme Ltd|Beta Corp|Clients · search “acme”" {
		t.Fatalf("labels = %v", gotLabels)
	}

	// The stored descriptor is compact: identifiers/queries only, no resolved labels or data.
	var stored string
	if err := f.db.QueryRow(`SELECT references_json FROM ai_messages WHERE role = 'user' ORDER BY id LIMIT 1`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "Acme") || strings.Contains(stored, "label") || strings.Contains(stored, "context") {
		t.Fatalf("stored references leaked resolved data: %s", stored)
	}
	var storedRefs []ReferenceInput
	if err := json.Unmarshal([]byte(stored), &storedRefs); err != nil || len(storedRefs) != 3 || storedRefs[2].Query != "q=acme&page=2" {
		t.Fatalf("stored references = %s, %v", stored, err)
	}

	dispatch := f.dispatcher.last()
	runCtx, err := f.service.WorkerRunContext(ctx, delegationRequest(dispatch, OperationRunContext))
	if err != nil {
		t.Fatal(err)
	}
	if len(runCtx.References) != 3 || !runCtx.References[2].Available || runCtx.References[2].Query != "q=acme" || len(runCtx.References[2].Context) == 0 {
		t.Fatalf("worker references = %+v", runCtx.References)
	}

	// Revocation after storage: reopening the conversation shows only safe unavailable states.
	resolver.setRevoked(true)
	conversationKey, err := ParseConversationID(view.Conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	afterRevoke, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, conversationKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, reference := range afterRevoke.Messages[0].References {
		if reference.Available || reference.Label != "" || reference.Summary != "" {
			t.Fatalf("revoked view reference = %+v", reference)
		}
	}
	runCtx, err = f.service.WorkerRunContext(ctx, delegationRequest(dispatch, OperationRunContext))
	if err != nil {
		t.Fatal(err)
	}
	for _, reference := range runCtx.References {
		if reference.Available || reference.Label != "" || reference.Query != "" || len(reference.Context) != 0 {
			t.Fatalf("revoked worker reference = %+v", reference)
		}
	}

	// Sending with an unavailable reference is rejected before messages are created.
	var before int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_messages`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	_, err = f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0,
		SendInput{Content: "Try again", ClientRequestID: "refs-send-2", References: refs[:1]}, identity.AuditContext{})
	if !errors.Is(err, ErrReferenceUnavailable) {
		t.Fatalf("revoked send err = %v", err)
	}
	var after int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_messages`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("rejected reference send created messages: before=%d after=%d", before, after)
	}
}

func TestResolveReferencesAndValidation(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	resolver := &fakeReferenceResolver{}
	f.service.SetReferenceResolver(resolver)

	views, err := f.service.ResolveReferences(ctx, f.owner, f.session, f.boot.WorkspaceID, []ReferenceInput{
		{Kind: ReferenceKindRecord, Type: ReferenceTypeClient, ID: "client-one"},
		{Kind: ReferenceKindList, Type: ReferenceTypeClients, Query: "q=acme"},
	})
	if err != nil || len(views) != 2 || views[0].Label != "Acme Ltd" || views[1].Summary != "2 matching clients" {
		t.Fatalf("resolved views = %+v, %v", views, err)
	}

	tooMany := make([]ReferenceInput, 9)
	for i := range tooMany {
		tooMany[i] = ReferenceInput{Kind: ReferenceKindRecord, Type: ReferenceTypeClient, ID: "id"}
	}
	cases := [][]ReferenceInput{
		tooMany,
		{{Kind: ReferenceKindRecord, Type: ReferenceTypeClients, ID: "id"}},
		{{Kind: ReferenceKindList, Type: ReferenceTypeClient, Query: ""}},
		{{Kind: "other", Type: ReferenceTypeClient, ID: "id"}},
		{{Kind: ReferenceKindRecord, Type: ReferenceTypeClient, ID: ""}},
		{{Kind: ReferenceKindRecord, Type: ReferenceTypeClient, ID: "id", Query: "q=x"}},
	}
	for _, refs := range cases {
		if _, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0,
			SendInput{Content: "Bad refs", References: refs}, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid refs %+v err = %v", refs, err)
		}
	}
}
