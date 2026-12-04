package jira

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"radar/internal/setup"
)

type jiraOAuthSystem struct {
	output func(context.Context, setup.Command) (string, error)
	run    func(context.Context, setup.Command) error
}

func (s jiraOAuthSystem) Output(ctx context.Context, c setup.Command) (string, error) {
	return s.output(ctx, c)
}
func (s jiraOAuthSystem) Run(ctx context.Context, c setup.Command) error { return s.run(ctx, c) }

func TestJiraOAuthRequiresQualifiedMissingProfileAndNeverLogsInDuringProbe(t *testing.T) {
	for _, scenario := range []string{"missing", "ambiguous missing", "renewal failed", "network", "rate limit", "malformed", "static", "wrong site"} {
		t.Run(scenario, func(t *testing.T) {
			configureJiraSource(t, "http://127.0.0.1:1", "{}")
			base := testTWGClient(t, func(setup.Command) (string, error) { return "", nil })
			doctors, logins := 0, 0
			sys := jiraOAuthSystem{output: func(ctx context.Context, c setup.Command) (string, error) {
				args := strings.Join(c.Args, " ")
				if strings.Contains(args, "whoami") {
					if scenario == "missing" {
						return `{"ok":false,"error":{"code":"AUTH_PROFILE_MISSING"}}`, errors.New("exit 1")
					}
					return "private-fixture", errors.New("network")
				}
				if strings.Contains(args, "auth profile list") {
					switch scenario {
					case "missing", "ambiguous missing":
						return `{"apiVersion":"v2","data":{"profiles":[]}}`, nil
					case "network", "rate limit":
						return "private-fixture", errors.New(scenario)
					case "malformed":
						return `{}`, nil
					}
				}
				if strings.Contains(args, "doctor") {
					doctors++
					if scenario == "renewal failed" {
						return "private-fixture", errors.New("ambiguous renewal")
					}
				}
				data, err := base.output(ctx, c)
				if scenario == "static" {
					data = strings.ReplaceAll(data, `"authMethod":"oauth"`, `"authMethod":"pat"`)
				}
				if scenario == "wrong site" {
					data = strings.ReplaceAll(data, "jira.example.test", "other.example.test")
				}
				return data, err
			}, run: func(context.Context, setup.Command) error { logins++; return nil }}
			connection, err := (Source{}).OAuthConnection(context.Background(), sys)
			if err != nil || connection.ID == "" || connection.SignInRequired != (scenario == "missing") || logins != 0 {
				t.Fatalf("connection=%+v err=%v logins=%d", connection, err, logins)
			}
			if scenario == "renewal failed" && doctors == 0 {
				t.Fatal("native renewal was not attempted")
			}
			if scenario == "static" || scenario == "wrong site" {
				if err := (Source{}).ReconnectOAuth(context.Background(), connection.ID, sys); err == nil || logins != 0 {
					t.Fatal("changed/static profile was reauthenticated")
				}
			}
		})
	}
}

func TestJiraOAuthReconnectPinsIdentityAndPreservesConfiguration(t *testing.T) {
	for _, scenario := range []string{"success", "missing profile", "cancelled", "wrong account", "wrong site", "changed config", "stale ID"} {
		t.Run(scenario, func(t *testing.T) {
			configureJiraSource(t, "http://127.0.0.1:1", "{}")
			path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "radar", "config.yaml")
			before, _ := os.ReadFile(path)
			_, connection, err := configuredOAuth()
			if err != nil || connection.ID == "" {
				t.Fatal(err)
			}
			base := testTWGClient(t, func(setup.Command) (string, error) { return "", nil })
			loggedIn := false
			logins := 0
			sys := jiraOAuthSystem{output: func(ctx context.Context, c setup.Command) (string, error) {
				if scenario == "missing profile" && !loggedIn && strings.Contains(strings.Join(c.Args, " "), "auth profile list") {
					return `{"apiVersion":"v2","data":{"profiles":[]}}`, nil
				}
				data, err := base.output(ctx, c)
				if loggedIn && scenario == "wrong account" {
					data = strings.ReplaceAll(data, "fixture-account", "another-account")
				}
				if loggedIn && scenario == "wrong site" {
					data = strings.ReplaceAll(data, "jira.example.test", "other.example.test")
				}
				return data, err
			}, run: func(_ context.Context, c setup.Command) error {
				logins++
				loggedIn = true
				want := "--profile radar login --force --site cloud-fixture"
				if scenario == "missing profile" {
					want = "login --new-profile radar --site cloud-fixture"
				}
				if c.Name != "twg" || strings.Join(c.Args, " ") != want {
					t.Fatalf("unexpected login: %+v", c)
				}
				if scenario == "cancelled" {
					return errors.New("private-fixture")
				}
				if scenario == "changed config" {
					if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(before), "fixture-account", "another-account")), 0600); err != nil {
						t.Fatal(err)
					}
				}
				return nil
			}}
			id := connection.ID
			if scenario == "stale ID" {
				id = "stale"
			}
			err = (Source{}).ReconnectOAuth(context.Background(), id, sys)
			wantSuccess := scenario == "success" || scenario == "missing profile"
			if (err == nil) != wantSuccess || err != nil && strings.Contains(err.Error(), "private-fixture") {
				t.Fatalf("err=%v", err)
			}
			wantLogins := 1
			if scenario == "stale ID" {
				wantLogins = 0
			}
			if logins != wantLogins {
				t.Fatalf("logins=%d", logins)
			}
			after, _ := os.ReadFile(path)
			if scenario != "changed config" && string(before) != string(after) {
				t.Fatal("reconnect rewrote configuration")
			}
		})
	}
}

func TestReleasedTWGReconnectRequiresNativeMissingProfileAndNeverRunsLogin(t *testing.T) {
	binary := os.Getenv("RADAR_TEST_TWG")
	if binary == "" {
		t.Skip("set RADAR_TEST_TWG to the verified TWG 1.3.8 binary")
	}
	configureJiraSource(t, "http://127.0.0.1:1", "{}")
	t.Setenv("TWG_CONFIG_DIR", t.TempDir())
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer proxy.Close()
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		t.Setenv(k, proxy.URL)
	}
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")
	logins := 0
	system := jiraOAuthSystem{output: func(ctx context.Context, c setup.Command) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, c.Args...)
		cmd.Env = c.Env
		data, err := cmd.Output()
		return string(data), err
	}, run: func(context.Context, setup.Command) error {
		logins++
		return errors.New("login forbidden in discovery fixture")
	}}
	connection, err := (Source{}).OAuthConnection(context.Background(), system)
	if err != nil || connection.ID == "" || !connection.SignInRequired || logins != 0 {
		t.Fatalf("native missing-profile qualification failed: required=%t err=%v logins=%d", connection.SignInRequired, err, logins)
	}
}
