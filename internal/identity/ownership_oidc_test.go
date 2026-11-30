package identity

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"github.com/go-jose/go-jose/v4"
)

func TestOwnershipOIDCSignedFreshAuthentication(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	service.now = time.Now
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, MembersManage)
	target := insertUser(t, service, db, "oidc-target@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, target, Member)
	member := memberIDFor(t, service, owner, target)
	key := newRSAKey(t)
	publicKey := jose.JSONWebKey{Key: &key.PublicKey, KeyID: "key-1", Algorithm: string(jose.RS256), Use: "sig"}
	var issuer, tokenResponse string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			writeJSON(t, w, map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/keys":
			writeJSON(t, w, map[string]any{"keys": []jose.JSONWebKey{publicKey}})
		case "/token":
			writeJSON(t, w, map[string]any{"access_token": "access", "token_type": "Bearer", "id_token": tokenResponse})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	issuer = server.URL
	cfg := config.OIDC{Enabled: true, ProviderID: "company", ProviderName: "Company", IssuerURL: issuer, ClientID: "client", ClientSecret: "secret", RedirectURL: "https://app.example.com/callback"}
	provider, err := buildOIDCProvider(ctx, cfg, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	registry := &OIDCRegistry{providers: map[string]*oidcProvider{"company": provider}}
	if _, err := db.Exec(`INSERT INTO external_identities (id, user_id, provider_id, issuer, subject, email, created_at) VALUES ('owner-external', ?, 'company', ?, 'owner-subject', 'owner@example.com', ?)`, bootstrap.UserID, issuer, timestamp(service.now())); err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, bootstrap.UserID, "oidc", "company", time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, subject string
		age           time.Duration
		valid         bool
	}{{"stale", "owner-subject", -5 * time.Minute, false}, {"wrong subject", "wrong", 0, false}, {"fresh", "owner-subject", 0, true}} {
		t.Run(tc.name, func(t *testing.T) {
			transaction, loginURL, err := registry.BeginOwnershipReauthentication(ctx, service, session.Secret, bootstrap.WorkspaceID, "propose", member)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := url.Parse(loginURL)
			if err != nil || parsed.Query().Get("prompt") != "login" || parsed.Query().Get("max_age") != "0" {
				t.Fatalf("OIDC fresh login options missing")
			}
			now := time.Now()
			tokenResponse = signIDToken(t, key, map[string]any{"iss": issuer, "sub": tc.subject, "aud": "client", "exp": now.Add(time.Minute).Unix(), "iat": now.Unix(), "auth_time": now.Add(tc.age).Unix(), "nonce": transaction.Nonce})
			proof, err := registry.CompleteOwnershipReauthentication(ctx, service, session.Secret, transaction.State, transaction.PKCEVerifier, transaction.Nonce, "code")
			if !tc.valid {
				if err == nil {
					t.Fatal("invalid authentication accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := service.ProposeOwnershipTransfer(ctx, session.Secret, bootstrap.WorkspaceID, member, OwnershipReauthentication{Password: proof}, AuditContext{}); !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("proof in password field: %v", err)
			}
			if err := service.ProposeOwnershipTransfer(ctx, session.Secret, bootstrap.WorkspaceID, member, OwnershipReauthentication{OIDCProof: proof}, AuditContext{}); err != nil {
				t.Fatal(err)
			}
			if err := service.ProposeOwnershipTransfer(ctx, session.Secret, bootstrap.WorkspaceID, member, OwnershipReauthentication{OIDCProof: proof}, AuditContext{}); !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("proof replay: %v", err)
			}
			if _, err := registry.CompleteOwnershipReauthentication(ctx, service, session.Secret, transaction.State, transaction.PKCEVerifier, transaction.Nonce, "code"); err == nil {
				t.Fatal("callback replay accepted")
			}
		})
	}
}

func TestOwnershipOIDCDenialConsumesBoundTransaction(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, MembersManage)
	target := insertUser(t, service, db, "denial-target@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, target, Member)
	member := memberIDFor(t, service, owner, target)
	registry := &OIDCRegistry{providers: map[string]*oidcProvider{"company": {id: "company", redirectURI: "https://app.example.com/callback"}}}
	session, err := service.CreateSession(ctx, bootstrap.UserID, "oidc", "company", time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherSession, err := service.CreateSession(ctx, target, "oidc", "company", time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	transaction, _, err := registry.BeginOwnershipReauthentication(ctx, service, session.Secret, bootstrap.WorkspaceID, "propose", member)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, secret, state, verifier, nonce string }{
		{"wrong user", otherSession.Secret, transaction.State, transaction.PKCEVerifier, transaction.Nonce},
		{"wrong state", session.Secret, "other", transaction.PKCEVerifier, transaction.Nonce},
		{"wrong verifier", session.Secret, transaction.State, "other", transaction.Nonce},
		{"wrong nonce", session.Secret, transaction.State, transaction.PKCEVerifier, "other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, _, err := registry.CancelOwnershipReauthentication(ctx, service, tc.secret, tc.state, tc.verifier, tc.nonce); !errors.Is(err, ErrOIDCTransaction) {
				t.Fatalf("cancel error = %v", err)
			}
		})
	}
	workspace, operation, gotMember, err := registry.CancelOwnershipReauthentication(ctx, service, session.Secret, transaction.State, transaction.PKCEVerifier, transaction.Nonce)
	if err != nil || workspace != bootstrap.WorkspaceID || operation != "propose" || gotMember != member {
		t.Fatalf("cancel returned workspace %v, operation %q, member %v, error %v", workspace, operation, gotMember, err)
	}
	if _, _, _, err := registry.CancelOwnershipReauthentication(ctx, service, session.Secret, transaction.State, transaction.PKCEVerifier, transaction.Nonce); !errors.Is(err, ErrOIDCTransaction) {
		t.Fatalf("replay error = %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM ownership_oidc_requests WHERE state_hash = ?`, hashSecret(transaction.State)).Scan(&count); err != nil || count != 0 {
		t.Fatalf("remaining ownership requests = %d, %v", count, err)
	}
}
