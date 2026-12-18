//go:build browser

package ssrtest

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

func TestSSRGeneratedStripeWebhookIngress(t *testing.T) {
	const event = `{"id":"evt_synthetic","object":"event","type":"refund.updated","account":null,"livemode":false,"created":1700000000,"api_version":"2026-10-28.endive","data":{"object":{"id":"re_synthetic","object":"refund","status":"pending","amount":123,"currency":"usd","payment_intent":"pi_synthetic","charge":"ch_synthetic"}}}`
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "rk_test_synthetic" || pass != "" || r.Method != http.MethodGet || r.Header.Get("Stripe-Version") != "2026-10-28.endive" {
			http.Error(w, "invalid synthetic request", http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/v1/account":
			fmt.Fprint(w, `{"id":"acct_synthetic","object":"account"}`)
		case "/v1/events/evt_synthetic":
			fmt.Fprint(w, event)
		default:
			http.Error(w, "synthetic outage", http.StatusServiceUnavailable)
		}
	}))
	defer provider.Close()

	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("enabled=%t", enabled), func(t *testing.T) {
			if enabled {
				t.Setenv("STRIPE_INTAKE_ENABLED", "1")
			} else {
				t.Setenv("STRIPE_INTAKE_ENABLED", "0")
			}
			_, ca := workspaceSMTP(t)
			origin, workspace, path := startSSRWorkspaceAppWithDB(t, "generated-finance", ca, stripeFixtureGuard(t, provider.URL))
			db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: path, MaxOpenConns: 1, MaxIdleConns: 1})
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			token := strings.Repeat("a", 43)
			hash := sha256.Sum256([]byte(token))
			keys := secretbox.New(map[int][]byte{config.GeneralKeyVersion: make([]byte, 32)}, config.GeneralKeyVersion)
			api, av, err := keys.Seal("rk_test_synthetic")
			if err != nil {
				t.Fatal(err)
			}
			secret, sv, err := keys.Seal("whsec_synthetic")
			if err != nil {
				t.Fatal(err)
			}
			_, err = db.Exec(`INSERT INTO finance_stripe_connections (workspace_id,stripe_account_id,environment,active,endpoint_token_hash,encrypted_api_key,api_key_version,encrypted_webhook_secret,webhook_secret_key_version,created_at,updated_at) VALUES (?,'acct_synthetic','test',TRUE,?,?,?,?,?,'2026-01-01','2026-01-01')`, workspace, hex.EncodeToString(hash[:]), api, av, secret, sv)
			if err != nil {
				t.Fatal(err)
			}
			stamp := time.Now().Unix()
			mac := hmac.New(sha256.New, []byte("whsec_synthetic"))
			fmt.Fprintf(mac, "%d.%s", stamp, event)
			valid := fmt.Sprintf("t=%d,v1=%x", stamp, mac.Sum(nil))
			bad := fmt.Sprintf("t=%d,v1=%s", stamp, strings.Repeat("0", 64))
			wantInvalid, wantValid := http.StatusNotFound, http.StatusNotFound
			if enabled {
				wantInvalid, wantValid = http.StatusBadRequest, http.StatusNoContent
			}
			for _, tc := range []struct {
				name, body, signature string
				want                  int
			}{
				{"invalid signature", event, bad, wantInvalid}, {"verified event", event, valid, wantValid}, {"replay", event, valid, wantValid}, {"oversized body", strings.Repeat("x", (1<<20)+1), bad, http.StatusRequestEntityTooLarge},
			} {
				t.Run(tc.name, func(t *testing.T) {
					req, err := http.NewRequest(http.MethodPost, origin+"/webhooks/stripe/"+token, strings.NewReader(tc.body))
					if err != nil {
						t.Fatal(err)
					}
					req.Header.Set("Stripe-Signature", tc.signature)
					resp, err := http.DefaultClient.Do(req)
					if err != nil {
						t.Fatal(err)
					}
					defer resp.Body.Close()
					if resp.StatusCode != tc.want {
						t.Fatalf("status = %d, want %d", resp.StatusCode, tc.want)
					}
				})
			}
			var count int
			if err := db.QueryRow(`SELECT COUNT(*) FROM finance_stripe_object_reviews WHERE workspace_id=?`, workspace).Scan(&count); err != nil {
				t.Fatal(err)
			}
			want := 0
			if enabled {
				want = 1
			}
			if count != want {
				t.Fatalf("reviews = %d, want %d", count, want)
			}
		})
	}
}

// stripeFixtureGuard replaces only the generated fixture's provider transport.
func stripeFixtureGuard(t *testing.T, providerURL string) func(string) map[string]string {
	t.Helper()
	return func(appDir string) map[string]string {
		t.Helper()
		canonical, err := filepath.EvalSymlinks(appDir)
		if err != nil {
			t.Fatal(err)
		}
		providerPath := filepath.Join(canonical, "internal/finance/stripe_provider.go")
		raw, err := os.ReadFile(providerPath)
		if err != nil {
			t.Fatal(err)
		}
		source := string(raw)
		for _, replacement := range [][2]string{{`"net/http"`, `"net/http"` + "\n\t" + `"net"`}, {`https://api.stripe.com`, providerURL}, {`&http.Client{Timeout: 10 * time.Second}`, `&http.Client{Timeout: 10 * time.Second, Transport: fixtureTransport{}, CheckRedirect: fixtureNoRedirect}`}} {
			if strings.Count(source, replacement[0]) != 1 {
				t.Fatalf("unexpected generated Stripe provider layout")
			}
			source = strings.Replace(source, replacement[0], replacement[1], 1)
		}
		address := strings.TrimPrefix(providerURL, "http://")
		source += fmt.Sprintf(`
var fixtureTCP = &http.Transport{Proxy:nil, DialContext:func(ctx context.Context, network, address string)(net.Conn,error){if network!="tcp" || address!=%q {return nil,errors.New("fixture blocked external dial")}; return (&net.Dialer{}).DialContext(ctx,"tcp",address)}}
type fixtureTransport struct{}
func (fixtureTransport) RoundTrip(r *http.Request)(*http.Response,error){if r.URL.Scheme!="http" || r.URL.Host!=%q{return nil,errors.New("fixture blocked external URL")}; return fixtureTCP.RoundTrip(r)}
func fixtureNoRedirect(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}
func FixtureStripeGuard(){r,e:=http.NewRequest("GET","https://api.stripe.com/v1/account",nil);if e!=nil{panic(e)};if _,e=(fixtureTransport{}).RoundTrip(r);e==nil{panic("fixture egress guard failed")}}
`, address, address)
		overlay := filepath.Join(canonical, "fixture-stripe-provider.go")
		if err := os.WriteFile(overlay, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		sentinel := `package main
import "example.com/browser/fixture/internal/finance"
func init(){finance.FixtureStripeGuard()}
`
		if err := os.WriteFile(filepath.Join(canonical, "cmd/server/fixture_stripe_guard.go"), []byte(sentinel), 0600); err != nil {
			t.Fatal(err)
		}
		unguarded := exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "unguarded"), "./cmd/server")
		unguarded.Dir = canonical
		if out, err := unguarded.CombinedOutput(); err == nil || !strings.Contains(string(out), "undefined: finance.FixtureStripeGuard") {
			t.Fatalf("unguarded fixture build did not fail closed: %v\n%s", err, out)
		}
		guardTest := fmt.Sprintf(`package finance
import("context";"net/http";"testing")
func TestFixtureTransportGuard(t *testing.T){FixtureStripeGuard();if fixtureTCP.Proxy!=nil{t.Fatal("proxy enabled")};if _,e:=fixtureTCP.DialContext(context.Background(),"tcp","api.stripe.com:443");e==nil{t.Fatal("external dial allowed")};if fixtureNoRedirect(nil,nil)!=http.ErrUseLastResponse{t.Fatal("redirect allowed")};r,e:=http.NewRequest("GET",%q+"/v1/account",nil);if e!=nil{t.Fatal(e)};r.SetBasicAuth("rk_test_synthetic","");r.Header.Set("Stripe-Version",stripeAPIVersion);p,e:=(fixtureTransport{}).RoundTrip(r);if e!=nil{t.Fatal(e)};defer p.Body.Close();if p.StatusCode!=200{t.Fatal(p.StatusCode)}}
`, providerURL)
		if err := os.WriteFile(filepath.Join(canonical, "internal/finance/fixture_transport_guard_test.go"), []byte(guardTest), 0600); err != nil {
			t.Fatal(err)
		}
		overlayData, err := json.Marshal(map[string]any{"Replace": map[string]string{providerPath: overlay}})
		if err != nil {
			t.Fatal(err)
		}
		overlayFile := filepath.Join(canonical, "fixture-overlay.json")
		if err := os.WriteFile(overlayFile, overlayData, 0600); err != nil {
			t.Fatal(err)
		}
		check := exec.Command("go", "test", "-overlay="+overlayFile, "./internal/finance", "-run", "^TestFixtureTransportGuard$", "-count=1")
		check.Dir = canonical
		if out, err := check.CombinedOutput(); err != nil {
			t.Fatalf("fixture guard: %v\n%s", err, out)
		}
		return map[string]string{providerPath: overlay, filepath.Join(appDir, "internal/finance/stripe_provider.go"): overlay}
	}
}
