package datadog

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"radar/internal/setup"
)

type pupOAuthSystem struct {
	output func(context.Context, setup.Command) (string, error)
	run    func(context.Context, setup.Command) error
}

func (s pupOAuthSystem) Output(ctx context.Context, c setup.Command) (string, error) {
	return s.output(ctx, c)
}
func (s pupOAuthSystem) Run(ctx context.Context, c setup.Command) error { return s.run(ctx, c) }

func TestPupOAuthProbeRenewsNativelyAndOnlyQualifiesMissingRefreshGrant(t *testing.T) {
	for _, scenario := range []string{"valid", "missing refresh", "expired", "revoked or unreachable", "malformed", "omitted refresh", "wrong site", "wrong session", "static"} {
		t.Run(scenario, func(t *testing.T) {
			configureDatadog(t, "tag:team:example")
			configureDatadogCLI(t)
			probes, logins := 0, 0
			sys := pupOAuthSystem{output: func(_ context.Context, c setup.Command) (string, error) {
				if c.Name != "pup" {
					t.Fatal("wrong executable")
				}
				if strings.Join(c.Args, " ") == "--version" {
					return "pup 2.0.0", nil
				}
				if strings.Join(c.Args, " ") != "--org radar --no-envelope --output json auth status" {
					t.Fatal(c.Args)
				}
				probes++ // This native status command attempts renewal before returning.
				data := oauthStatus
				switch scenario {
				case "missing refresh":
					data = strings.ReplaceAll(data, `"has_refresh":true`, `"has_refresh":false`)
				case "expired":
					data = strings.ReplaceAll(data, `"status":"valid"`, `"status":"expired"`)
				case "revoked or unreachable":
					return "private-fixture", errors.New("ambiguous failure")
				case "malformed":
					data = `{}`
				case "omitted refresh":
					data = strings.ReplaceAll(data, `"has_refresh":true,`, "")
				case "wrong site":
					data = strings.ReplaceAll(data, "datadoghq.eu", "datadoghq.com")
				case "wrong session":
					data = strings.ReplaceAll(data, `"org":"radar"`, `"org":"other"`)
				case "static":
					data = strings.ReplaceAll(data, `"token_type":"Bearer"`, `"token_type":"Bearer","auth_method":"api_key"`)
				}
				return data, nil
			}, run: func(context.Context, setup.Command) error { logins++; return nil }}
			connection, err := (Source{}).OAuthConnection(context.Background(), sys)
			if connection.SignInRequired != (scenario == "missing refresh") || probes != 1 || logins != 0 {
				t.Fatalf("connection=%+v err=%v probes=%d logins=%d", connection, err, probes, logins)
			}
			if (scenario == "wrong site" || scenario == "wrong session" || scenario == "static") && connection.ID != "" {
				t.Fatal("offered reauthentication of another/static connection")
			}
		})
	}
}

func TestPupOAuthReconnectTargetsNamedSessionAndVerifiesWithoutChangingSettings(t *testing.T) {
	for _, scenario := range []string{"success", "cancelled", "wrong site", "static", "changed config", "stale ID"} {
		t.Run(scenario, func(t *testing.T) {
			configureDatadog(t, "tag:team:example")
			configureDatadogCLI(t)
			path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "radar", "config.yaml")
			before, _ := os.ReadFile(path)
			_, connection, err := configuredOAuth()
			if err != nil || connection.ID == "" {
				t.Fatal(err)
			}
			loggedIn := false
			logins := 0
			sys := pupOAuthSystem{output: func(_ context.Context, c setup.Command) (string, error) {
				if c.Args[0] == "--version" {
					return "pup 2.0.0", nil
				}
				data := oauthStatus
				if loggedIn && scenario == "wrong site" {
					data = strings.ReplaceAll(data, "datadoghq.eu", "datadoghq.com")
				}
				if scenario == "static" {
					data = strings.ReplaceAll(data, `"token_type":"Bearer"`, `"token_type":"Bearer","auth_method":"api_key"`)
				}
				return data, nil
			}, run: func(_ context.Context, c setup.Command) error {
				logins++
				loggedIn = true
				if c.Name != "pup" || strings.Join(c.Args, " ") != "auth login --site datadoghq.eu --org radar --scopes monitors_read" {
					t.Fatalf("wrong target: %+v", c)
				}
				if scenario == "cancelled" {
					return errors.New("private-fixture")
				}
				if scenario == "changed config" {
					if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(before), `"monitor_query":`, `"site":"datadoghq.com","monitor_query":`)), 0600); err != nil {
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
			if (err == nil) != (scenario == "success") || err != nil && strings.Contains(err.Error(), "private-fixture") {
				t.Fatalf("err=%v", err)
			}
			wantLogins := 1
			if scenario == "stale ID" || scenario == "static" {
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

// The actual released CLI must positively identify static authentication; a
// hand-written OAuth status fixture alone cannot establish this boundary.
func TestReleasedPupReconnectExcludesStaticCredentials(t *testing.T) {
	binary := os.Getenv("RADAR_TEST_PUP")
	if binary == "" {
		t.Skip("set RADAR_TEST_PUP to the verified Pup 2.0.0 binary")
	}
	for _, configuration := range []string{"access_token: static-fixture\n", "api_key: key-fixture\napp_key: app-fixture\n"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(configuration), 0600); err != nil {
			t.Fatal(err)
		}
		env := pupEnv(defaultSite, "radar")
		filtered := env[:0]
		for _, e := range env {
			if !strings.HasPrefix(e, "PUP_CONFIG_DIR=") && !strings.HasPrefix(e, "DD_TOKEN_STORAGE=") {
				filtered = append(filtered, e)
			}
		}
		env = append(filtered, "PUP_CONFIG_DIR="+dir, "DD_TOKEN_STORAGE=file")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		cmd := exec.CommandContext(ctx, binary, pupArgs(connection{Site: defaultSite, Org: "radar"}, "auth", "status")...)
		cmd.Env = env
		data, err := cmd.Output()
		cancel()
		required, eligible := pupReconnectState(connection{Site: defaultSite, Org: "radar"}, string(data), err)
		if required || eligible {
			t.Fatalf("native static auth entered reconnect path: required=%t eligible=%t", required, eligible)
		}
	}
}
