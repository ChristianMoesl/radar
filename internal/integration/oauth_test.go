package integration

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"radar/internal/setup"
)

type oauthFixture struct {
	name               string
	connection         OAuthConnection
	probeErr, loginErr error
	probes, logins     int
}

func (f *oauthFixture) Descriptor() Descriptor { return Descriptor{Name: f.name} }
func (f *oauthFixture) OAuthConnection(context.Context, OAuthSystem) (OAuthConnection, error) {
	f.probes++
	return f.connection, f.probeErr
}
func (f *oauthFixture) ReconnectOAuth(_ context.Context, id string, _ OAuthSystem) error {
	if id != f.connection.ID {
		panic("wrong connection")
	}
	f.logins++
	return f.loginErr
}

func TestOAuthRegistryDiscoveryNeverLogsInAndIsProviderGeneric(t *testing.T) {
	a := &oauthFixture{name: "future", connection: OAuthConnection{ID: "one", Label: "Future", SignInRequired: true}}
	b := &oauthFixture{name: "another", probeErr: errors.New("private-fixture")}
	r := NewRegistry(a, b)
	got := r.OAuthConnections(context.Background(), nil)
	if len(got) != 1 || got[0].Source != "future" || !got[0].SignInRequired || a.probes != 1 || b.probes != 1 || a.logins != 0 || b.logins != 0 {
		t.Fatalf("discovery = %+v", got)
	}
}
func TestOAuthRegistryTargetsOneExactConnectionAndSanitizesFailure(t *testing.T) {
	a := &oauthFixture{name: "first", connection: OAuthConnection{ID: "one", Label: "First"}}
	b := &oauthFixture{name: "second", connection: OAuthConnection{ID: "two", Label: "Second"}, loginErr: errors.New("private-fixture")}
	r := NewRegistry(a, b)
	for _, c := range []OAuthConnection{{Source: "missing", ID: "two"}, {Source: "second", ID: "stale"}} {
		if err := r.ReconnectOAuth(context.Background(), c, false, nil); err == nil {
			t.Fatal("accepted stale/unknown connection")
		}
	}
	if a.logins != 0 || b.logins != 0 {
		t.Fatal("stale selection caused login")
	}
	err := r.ReconnectOAuth(context.Background(), OAuthConnection{Source: "second", ID: "two"}, false, nil)
	if err == nil || strings.Contains(err.Error(), "private-fixture") || a.logins != 0 || b.logins != 1 {
		t.Fatalf("err=%v first=%d second=%d", err, a.logins, b.logins)
	}
}
func TestOAuthConnectionIDPinsEverySelectorWithoutDelimiterCollisions(t *testing.T) {
	a := OAuthConnectionID("future", "a:b", "c")
	if a != OAuthConnectionID("future", "a:b", "c") || a == OAuthConnectionID("future", "a", "b:c") || a == OAuthConnectionID("other", "a:b", "c") {
		t.Fatal("unsafe connection identity")
	}
}
func TestOAuthCommandsKeepHeadlessDiagnosticsPrivateAndAttachForegroundIO(t *testing.T) {
	s := OAuthCommands{}
	data, err := s.Output(context.Background(), setup.Command{Name: "sh", Args: []string{"-c", `printf '{"code":"required"}'; printf private-fixture >&2; exit 1`}})
	if err == nil || data != `{"code":"required"}` || strings.Contains(err.Error(), "private-fixture") {
		t.Fatalf("data=%q err=%v", data, err)
	}
	dir := t.TempDir()
	data, err = s.Output(context.Background(), setup.Command{Name: "sh", Dir: dir, Args: []string{"-c", "pwd; exit 1"}})
	if err == nil || strings.TrimSpace(data) != dir {
		t.Fatal("headless discovery lost its provider-owned working directory")
	}
	var out, diagnostic bytes.Buffer
	s = OAuthCommands{Stdin: strings.NewReader("fixture\n"), Stdout: &out, Stderr: &diagnostic}
	if err := s.Run(context.Background(), setup.Command{Name: "sh", Args: []string{"-c", `read value; printf '%s' "$value"; printf notice >&2`}}); err != nil || out.String() != "fixture" || diagnostic.String() != "notice" {
		t.Fatalf("foreground IO: %q %q %v", out.String(), diagnostic.String(), err)
	}
}

func TestOAuthAutomaticReconnectRevalidatesSignInIntentAfterSilentRenewal(t *testing.T) {
	for _, required := range []bool{false, true} {
		provider := &oauthFixture{name: "future", connection: OAuthConnection{ID: "one", Label: "Future", SignInRequired: required}}
		r := NewRegistry(provider)
		request := OAuthConnection{Source: "future", ID: "one", SignInRequired: true}
		if err := r.ReconnectOAuth(context.Background(), request, true, nil); err != nil {
			t.Fatal(err)
		}
		want := 0
		if required {
			want = 1
		}
		if provider.logins != want {
			t.Fatal("automatic login ignored fresh sign-in intent")
		}
		if err := r.ReconnectOAuth(context.Background(), request, false, nil); err != nil || provider.logins != want+1 {
			t.Fatal("explicit retry lost user intent")
		}
	}
}
