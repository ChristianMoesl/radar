package datadog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"radar/internal/setup"
)

// Runs the actual checksum-verified release against a local fixture. It proves
// CLI parsing/auth precedence, not live Datadog OAuth or provider permissions.
func TestReleasedPupOAuthGuard(t *testing.T) {
	binary := os.Getenv("RADAR_TEST_PUP")
	if binary == "" {
		t.Skip("set RADAR_TEST_PUP to the verified Pup 2.0.0 binary")
	}
	dir := t.TempDir()
	t.Setenv("PUP_CONFIG_DIR", dir)
	t.Setenv("DD_TOKEN_STORAGE", "file")
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("access_token: static-fixture\napi_key: key-fixture\napp_key: app-fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tokens, _ := json.Marshal(map[string]any{"radar": map[string]any{"access_token": "oauth-fixture", "refresh_token": "refresh-fixture", "token_type": "Bearer", "expires_in": 3600, "issued_at": time.Now().Unix(), "scope": "monitors_read"}})
	if err := os.WriteFile(filepath.Join(dir, "tokens_datadoghq_eu.json"), tokens, 0600); err != nil {
		t.Fatal(err)
	}
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.Header.Get("Authorization") != "Bearer oauth-fixture" || r.Header.Get("DD-API-KEY") != "" || r.Header.Get("DD-APPLICATION-KEY") != "" {
			t.Error("request used something other than the named OAuth session")
		}
		if !strings.Contains(r.URL.Query().Get("query"), "status:(Alert)") {
			t.Error("status filtering missing")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"total_count":0,"page_count":0},"monitors":[]}`))
	}))
	defer server.Close()
	output := func(ctx context.Context, c setup.Command) (string, error) {
		cmd := exec.CommandContext(ctx, binary, c.Args...)
		cmd.Env = append(c.Env, "PUP_MOCK_SERVER="+server.URL)
		b, e := cmd.Output()
		return string(b), e
	}
	cfg := connection{Site: defaultSite, Org: "radar"}
	if _, err := (apiClient{output: output}).Search(context.Background(), cfg, "tag:team:platform", []string{"Alert"}); err != nil {
		t.Fatal(err)
	}
	if count.Load() != 1 {
		t.Fatal("monitor query count", count.Load())
	}
	cfg.Org = "missing"
	// Exercise the guarded request directly to cover a session disappearing after
	// status verification. Valid config-file API keys must never reach the wire.
	if _, err := pupOutput(context.Background(), cfg, pupArgs(cfg, "api", "/api/v1/monitor/search"), output); err == nil {
		t.Fatal("missing OAuth session accepted")
	}
	if count.Load() != 1 {
		t.Fatal("fallback sent a request")
	}
}

// Datadog documents current_user as requiring valid authentication, with no
// additional permissions. This fixture qualifies the pinned CLI's raw GET and
// selected-session bearer transport; it cannot prove production authorization.
func TestReleasedPupReconnectVerifiesAuthenticatedOrganization(t *testing.T) {
	binary := os.Getenv("RADAR_TEST_PUP")
	if binary == "" {
		t.Skip("set RADAR_TEST_PUP to the verified Pup 2.0.0 binary")
	}
	for _, scenario := range []string{"matching", "different org", "missing org", "forbidden", "rate limited", "missing session"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PUP_CONFIG_DIR", dir)
			t.Setenv("DD_TOKEN_STORAGE", "file")
			t.Setenv("HOME", dir)
			if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("access_token: static-fixture\napi_key: key-fixture\napp_key: app-fixture\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if scenario != "missing session" {
				tokens, _ := json.Marshal(map[string]any{"radar": map[string]any{"access_token": "oauth-fixture", "refresh_token": "refresh-fixture", "token_type": "Bearer", "expires_in": 3600, "issued_at": time.Now().Unix(), "scope": "monitors_read"}})
				if err := os.WriteFile(filepath.Join(dir, "tokens_datadoghq_eu.json"), tokens, 0600); err != nil {
					t.Fatal(err)
				}
			}
			var reads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reads.Add(1)
				if r.Method != http.MethodGet || r.URL.Path != "/api/v2/current_user" || r.URL.RawQuery != "" {
					t.Error("unexpected identity endpoint/method")
				}
				if r.Header.Get("Authorization") != "Bearer oauth-fixture" || r.Header.Get("DD-API-KEY") != "" || r.Header.Get("DD-APPLICATION-KEY") != "" {
					t.Error("identity request did not use only selected OAuth bearer")
				}
				w.Header().Set("Content-Type", "application/json")
				data := pupCurrentUserFixture
				switch scenario {
				case "different org":
					data = strings.ReplaceAll(data, "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222")
				case "missing org":
					data = `{"data":{"type":"users","id":"private-fixture"}}`
				case "forbidden":
					w.WriteHeader(http.StatusForbidden)
					data = `{"errors":["private-fixture"]}`
				case "rate limited":
					w.WriteHeader(http.StatusTooManyRequests)
					data = `{"errors":["private-fixture"]}`
				}
				_, _ = w.Write([]byte(data))
			}))
			defer server.Close()
			output := func(ctx context.Context, c setup.Command) (string, error) {
				cmd := exec.CommandContext(ctx, binary, c.Args...)
				cmd.Env = append(c.Env, "PUP_MOCK_SERVER="+server.URL)
				data, err := cmd.Output()
				return string(data), err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			err := verifyPupOrganization(ctx, connection{Site: defaultSite, Org: "radar"}, "11111111-1111-4111-8111-111111111111", output)
			if (err == nil) != (scenario == "matching") || err != nil && strings.Contains(err.Error(), "private-fixture") {
				t.Fatalf("native identity qualification failed: %v", err)
			}
			want := int32(1)
			if scenario == "missing session" {
				want = 0
			}
			if reads.Load() != want {
				t.Fatalf("identity reads=%d want=%d", reads.Load(), want)
			}
		})
	}
}
