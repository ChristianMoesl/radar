package collector

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"radar/internal/integration"
)

type oauthCollectorTrap struct{ probes, logins int }

func (*oauthCollectorTrap) Descriptor() integration.Descriptor {
	return integration.Descriptor{Name: "future-oauth"}
}
func (*oauthCollectorTrap) Collect(context.Context, integration.CollectRequest) integration.CollectResult {
	return integration.CollectResult{Complete: true}
}
func (s *oauthCollectorTrap) OAuthConnection(context.Context, integration.OAuthSystem) (integration.OAuthConnection, error) {
	s.probes++
	return integration.OAuthConnection{ID: "one", Label: "Future", SignInRequired: true}, nil
}
func (s *oauthCollectorTrap) ReconnectOAuth(context.Context, string, integration.OAuthSystem) error {
	s.logins++
	return nil
}

func TestBackgroundCollectionNeverDiscoversOrStartsForegroundOAuth(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	source := &oauthCollectorTrap{}
	result := Collect(context.Background(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)), []integration.Source{source})
	if !result.Complete["future-oauth"] || source.probes != 0 || source.logins != 0 {
		t.Fatal("background collection invoked foreground OAuth")
	}
}
