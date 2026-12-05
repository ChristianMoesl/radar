package datadog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"radar/internal/setup"
)

const pupOAuthSessionsFixture = `[{"site":"datadoghq.eu","org":"radar","org_uuid":"11111111-1111-4111-8111-111111111111"}]`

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
				if strings.HasSuffix(strings.Join(c.Args, " "), "auth list") {
					return pupOAuthSessionsFixture, nil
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
				if strings.HasSuffix(strings.Join(c.Args, " "), "auth list") {
					return pupOAuthSessionsFixture, nil
				}
				if strings.Contains(strings.Join(c.Args, " "), "api /api/v2/current_user") {
					return pupCurrentUserFixture, nil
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
				if c.Name != "pup" || strings.Join(c.Args, " ") != "auth login --site datadoghq.eu --org radar --scopes monitors_read --org-uuid 11111111-1111-4111-8111-111111111111" {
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
			selected, probeErr := (Source{}).OAuthConnection(context.Background(), sys)
			if probeErr != nil {
				t.Fatal(probeErr)
			}
			id := selected.ID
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

func TestPupReconnectRejectsRelabeledLoginEvenWhenOldSessionIsStillValid(t *testing.T) {
	configureDatadog(t, "tag:team:example")
	configureDatadogCLI(t)
	loggedIn := false
	sys := pupOAuthSystem{output: func(_ context.Context, c setup.Command) (string, error) {
		switch {
		case len(c.Args) == 1 && c.Args[0] == "--version":
			return "pup 2.0.0", nil
		case strings.HasSuffix(strings.Join(c.Args, " "), "auth list"):
			data := `[{"site":"datadoghq.eu","org":"radar","org_uuid":"11111111-1111-4111-8111-111111111111"}]`
			if loggedIn {
				data = `[{"site":"datadoghq.eu","org":"radar","org_uuid":"11111111-1111-4111-8111-111111111111"},{"site":"datadoghq.eu","org":"Other [22222222]","org_uuid":"22222222-2222-4222-8222-222222222222"}]`
			}
			return data, nil
		default:
			return oauthStatus, nil // Native mismatch leaves the old session usable.
		}
	}, run: func(context.Context, setup.Command) error { loggedIn = true; return nil }}
	connection, err := (Source{}).OAuthConnection(context.Background(), sys)
	if err != nil {
		t.Fatal(err)
	}
	if err := (Source{}).ReconnectOAuth(context.Background(), connection.ID, sys); err == nil {
		t.Fatal("accepted an unrelated relabeled login because the old selected session still passed auth status")
	}
}

func TestPupReconnectRevalidatesSessionMetadataWithoutAutomaticDowngrade(t *testing.T) {
	for _, scenario := range []string{"missing selected", "duplicate selected", "wrong site", "malformed", "null", "failed", "invalid uuid", "changed selected uuid", "changed other uuid", "missing other", "new other", "expiry only", "case only"} {
		t.Run(scenario, func(t *testing.T) {
			configureDatadog(t, "tag:team:example")
			configureDatadogCLI(t)
			before := `[{"site":"datadoghq.eu","org":"radar","org_uuid":"11111111-1111-4111-8111-111111111111"},{"site":"datadoghq.com","org":"other","org_uuid":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}]`
			after := before
			switch scenario {
			case "missing selected":
				before = `[]`
			case "duplicate selected":
				before = `[{"site":"datadoghq.eu","org":"radar"},{"site":"datadoghq.eu","org":"radar"}]`
			case "wrong site":
				before = strings.ReplaceAll(before, "datadoghq.eu", "us3.datadoghq.com")
			case "malformed":
				before = `{}`
			case "null":
				before = `null`
			case "invalid uuid":
				before = strings.ReplaceAll(before, "11111111-1111-4111-8111-111111111111", "private-fixture")
			case "changed selected uuid":
				after = strings.ReplaceAll(before, "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222")
			case "changed other uuid":
				after = strings.ReplaceAll(before, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
			case "missing other":
				after = pupOAuthSessionsFixture
			case "new other":
				after = strings.TrimSuffix(before, "]") + `,{"site":"datadoghq.eu","org":"new"}]`
			case "expiry only":
				after = strings.ReplaceAll(before, `"org":"radar"`, `"expires_at":"2030-01-01T00:00:00Z","status":"valid","org":"radar"`)
			case "case only":
				after = strings.ReplaceAll(before, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA")
			}
			loggedIn := false
			logins := 0
			sys := pupOAuthSystem{output: func(_ context.Context, c setup.Command) (string, error) {
				if c.Args[0] == "--version" {
					return "pup 2.0.0", nil
				}
				if strings.HasSuffix(strings.Join(c.Args, " "), "auth list") {
					if scenario == "failed" {
						return "private-fixture", errors.New("private-fixture")
					}
					if loggedIn {
						return after, nil
					}
					return before, nil
				}
				if strings.Contains(strings.Join(c.Args, " "), "api /api/v2/current_user") {
					return pupCurrentUserFixture, nil
				}
				if loggedIn {
					return oauthStatus, nil
				}
				return strings.ReplaceAll(oauthStatus, `"has_refresh":true`, `"has_refresh":false`), nil
			}, run: func(context.Context, setup.Command) error { loggedIn = true; logins++; return nil }}
			selected, err := (Source{}).OAuthConnection(context.Background(), sys)
			if err != nil {
				t.Fatal(err)
			}
			preflightFailure := scenario == "missing selected" || scenario == "duplicate selected" || scenario == "wrong site" || scenario == "malformed" || scenario == "null" || scenario == "failed" || scenario == "invalid uuid"
			if preflightFailure && selected.SignInRequired {
				t.Fatal("unqualified metadata kept automatic sign-in intent")
			}
			err = (Source{}).ReconnectOAuth(context.Background(), selected.ID, sys)
			success := scenario == "expiry only" || scenario == "case only"
			if (err == nil) != success || err != nil && strings.Contains(err.Error(), "private-fixture") {
				t.Fatalf("unexpected result %v", err)
			}
			if preflightFailure && logins != 0 || !preflightFailure && logins != 1 {
				t.Fatalf("logins=%d", logins)
			}
		})
	}
}

func TestPupOAuthConnectionIdentityPinsPublicOrgUUID(t *testing.T) {
	cfg := connection{Site: "datadoghq.eu", Org: "radar"}
	key := pupSessionSelector{cfg.Site, cfg.Org}
	a := pupOAuthConnectionID(cfg, map[pupSessionSelector]string{key: "11111111-1111-4111-8111-111111111111"})
	b := pupOAuthConnectionID(cfg, map[pupSessionSelector]string{key: "22222222-2222-4222-8222-222222222222"})
	if a == b {
		t.Fatal("different organization metadata inherited an old reconnect selection/automatic attempt")
	}
}

func TestReleasedPupReconnectUsesPublicSessionMetadataWithoutReadingTokens(t *testing.T) {
	binary := os.Getenv("RADAR_TEST_PUP")
	if binary == "" {
		t.Skip("set RADAR_TEST_PUP to the verified Pup 2.0.0 binary")
	}
	configureDatadog(t, "tag:team:example")
	configureDatadogCLI(t)
	dir := t.TempDir()
	t.Setenv("PUP_CONFIG_DIR", dir)
	t.Setenv("DD_TOKEN_STORAGE", "file")
	t.Setenv("HOME", dir)
	if err := os.WriteFile(filepath.Join(dir, "sessions.json"), []byte(pupOAuthSessionsFixture), 0600); err != nil {
		t.Fatal(err)
	}
	// The fixture creates a synthetic CLI store; application code only asks the
	// real CLI for public metadata. No credential token command or login runs.
	tokens := fmt.Sprintf(`{"radar":{"access_token":"oauth-fixture","refresh_token":"","token_type":"Bearer","expires_in":3600,"issued_at":%d,"scope":"monitors_read"}}`, time.Now().Unix())
	if err := os.WriteFile(filepath.Join(dir, "tokens_datadoghq_eu.json"), []byte(tokens), 0600); err != nil {
		t.Fatal(err)
	}
	system := pupOAuthSystem{output: func(ctx context.Context, c setup.Command) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, c.Args...)
		cmd.Env = c.Env
		data, err := cmd.Output()
		return string(data), err
	}, run: func(context.Context, setup.Command) error { t.Fatal("metadata discovery attempted login"); return nil }}
	selected, err := (Source{}).OAuthConnection(context.Background(), system)
	want := pupOAuthConnectionID(connection{Site: defaultSite, Org: "radar"}, map[pupSessionSelector]string{{defaultSite, "radar"}: "11111111-1111-4111-8111-111111111111"})
	if err != nil || selected.ID != want || !selected.SignInRequired {
		t.Fatalf("native metadata selection failed: required=%t err=%v", selected.SignInRequired, err)
	}
}

func TestPupReconnectRefusesStaleOrganizationSelectionBeforeLogin(t *testing.T) {
	configureDatadog(t, "tag:team:example")
	configureDatadogCLI(t)
	metadata := pupOAuthSessionsFixture
	logins := 0
	system := pupOAuthSystem{output: func(_ context.Context, c setup.Command) (string, error) {
		if c.Args[0] == "--version" {
			return "pup 2.0.0", nil
		}
		if strings.HasSuffix(strings.Join(c.Args, " "), "auth list") {
			return metadata, nil
		}
		return oauthStatus, nil
	}, run: func(context.Context, setup.Command) error { logins++; return nil }}
	selected, err := (Source{}).OAuthConnection(context.Background(), system)
	if err != nil {
		t.Fatal(err)
	}
	metadata = strings.ReplaceAll(metadata, "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222")
	if err := (Source{}).ReconnectOAuth(context.Background(), selected.ID, system); err == nil || logins != 0 {
		t.Fatal("stale organization selection started a login")
	}
	fresh, err := (Source{}).OAuthConnection(context.Background(), system)
	if err != nil || fresh.ID == selected.ID {
		t.Fatal("changed organization kept an old reconnect ID")
	}
}

func TestPupOAuthSessionComparisonIgnoresOrderNotOtherIdentity(t *testing.T) {
	cfg := connection{Site: "datadoghq.eu", Org: "radar"}
	selected := pupSessionSelector{cfg.Site, cfg.Org}
	other := pupSessionSelector{"datadoghq.com", "other"}
	before := map[pupSessionSelector]string{selected: "11111111-1111-4111-8111-111111111111", other: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}
	after := map[pupSessionSelector]string{other: before[other], selected: before[selected]}
	if !samePupOAuthSessions(before, after) {
		t.Fatal("listing order changed connection identity")
	}
	after[selected] = "22222222-2222-4222-8222-222222222222"
	if samePupOAuthSessions(before, after) {
		t.Fatal("changed known selected UUID was accepted")
	}
	before[selected] = ""
	if samePupOAuthSessions(before, after) {
		t.Fatal("login with no expected organization was accepted")
	}
}

const pupCurrentUserFixture = `{"data":{"id":"user-fixture","type":"users","relationships":{"org":{"data":{"type":"orgs","id":"11111111-1111-4111-8111-111111111111"}}}}}`

func TestPupReconnectRejectsAuthenticatedOrganizationMismatch(t *testing.T) {
	configureDatadog(t, "tag:team:example")
	configureDatadogCLI(t)
	logins, identityReads := 0, 0
	system := pupOAuthSystem{output: func(_ context.Context, c setup.Command) (string, error) {
		switch {
		case c.Args[0] == "--version":
			return "pup 2.0.0", nil
		case strings.HasSuffix(strings.Join(c.Args, " "), "auth list"):
			return pupOAuthSessionsFixture, nil
		case strings.Contains(strings.Join(c.Args, " "), "api /api/v2/current_user"):
			identityReads++
			return strings.ReplaceAll(pupCurrentUserFixture, "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"), nil
		default:
			return oauthStatus, nil // Local session metadata remains healthy and unchanged.
		}
	}, run: func(context.Context, setup.Command) error { logins++; return nil }}
	selected, err := (Source{}).OAuthConnection(context.Background(), system)
	if err != nil {
		t.Fatal(err)
	}
	if err := (Source{}).ReconnectOAuth(context.Background(), selected.ID, system); err == nil {
		t.Fatal("accepted callback routing metadata without verifying the authenticated organization")
	}
	if logins != 1 || identityReads != 1 {
		t.Fatalf("logins=%d identity reads=%d", logins, identityReads)
	}
}

func TestPupReconnectRequiresExpectedOrganizationBeforeAnyLogin(t *testing.T) {
	configureDatadog(t, "tag:team:example")
	configureDatadogCLI(t)
	logins := 0
	system := pupOAuthSystem{output: func(_ context.Context, c setup.Command) (string, error) {
		if c.Args[0] == "--version" {
			return "pup 2.0.0", nil
		}
		if strings.HasSuffix(strings.Join(c.Args, " "), "auth list") {
			return `[{"site":"datadoghq.eu","org":"radar"}]`, nil
		}
		return strings.ReplaceAll(oauthStatus, `"has_refresh":true`, `"has_refresh":false`), nil
	}, run: func(context.Context, setup.Command) error { logins++; return nil }}
	selected, err := (Source{}).OAuthConnection(context.Background(), system)
	if err != nil {
		t.Fatal(err)
	}
	if selected.SignInRequired {
		t.Fatal("missing expected organization UUID triggered automatic sign-in")
	}
	if err := (Source{}).ReconnectOAuth(context.Background(), selected.ID, system); err == nil || logins != 0 {
		t.Fatal("unverifiable selected organization started login")
	}
}

func TestPupAuthenticatedOrganizationRequiresCurrentUserOrgRelationship(t *testing.T) {
	for _, scenario := range []string{"matching", "UUID case", "other organization", "other orgs only", "missing relationship", "wrong resource type", "wrong org type", "malformed", "null", "API errors", "forbidden", "rate limited", "unreachable", "missing expected"} {
		t.Run(scenario, func(t *testing.T) {
			cfg := connection{Site: defaultSite, Org: "radar"}
			expected := "11111111-1111-4111-8111-111111111111"
			calls := 0
			data := pupCurrentUserFixture
			var failure error
			switch scenario {
			case "UUID case":
				expected = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
				data = strings.ReplaceAll(data, "11111111-1111-4111-8111-111111111111", strings.ToUpper(expected))
			case "other organization":
				data = strings.ReplaceAll(data, expected, "22222222-2222-4222-8222-222222222222")
			case "other orgs only":
				data = strings.ReplaceAll(data, `"org":`, `"other_orgs":`)
			case "missing relationship":
				data = `{"data":{"type":"users","id":"private-fixture"}}`
			case "wrong resource type":
				data = strings.ReplaceAll(data, `"type":"users"`, `"type":"orgs"`)
			case "wrong org type":
				data = strings.ReplaceAll(data, `"type":"orgs"`, `"type":"users"`)
			case "malformed":
				data = "private-fixture"
			case "null":
				data = "null"
			case "API errors":
				data = strings.TrimSuffix(data, "}") + `,"errors":["private-fixture"]}`
			case "forbidden", "rate limited", "unreachable":
				failure = errors.New("private-fixture")
				data = "private-fixture"
			case "missing expected":
				expected = ""
			}
			output := func(_ context.Context, c setup.Command) (string, error) {
				calls++
				if c.Name != "pup" || strings.Join(c.Args, " ") != "--org radar --no-envelope --output json api /api/v2/current_user" {
					t.Fatalf("unexpected identity request: %+v", c)
				}
				env := strings.Join(c.Env, "\n")
				if !strings.Contains(env, "DD_SITE=datadoghq.eu\n") || !strings.Contains(env, "DD_ORG=radar\n") {
					t.Fatal("identity request lost selected site/session")
				}
				return data, failure
			}
			err := verifyPupOrganization(context.Background(), cfg, expected, output)
			if (err == nil) != (scenario == "matching" || scenario == "UUID case") || err != nil && strings.Contains(err.Error(), "private-fixture") {
				t.Fatalf("unexpected or unsanitized identity result: %v", err)
			}
			want := 1
			if scenario == "missing expected" {
				want = 0
			}
			if calls != want {
				t.Fatalf("calls=%d want=%d", calls, want)
			}
		})
	}
}
