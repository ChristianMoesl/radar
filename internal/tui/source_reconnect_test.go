package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"radar/internal/integration"
	"radar/internal/protocol"
)

type sourceOAuthFixture struct {
	name           string
	connection     integration.OAuthConnection
	probes, logins int
	failure        error
}

func (f *sourceOAuthFixture) Descriptor() integration.Descriptor {
	return integration.Descriptor{Name: f.name}
}
func (f *sourceOAuthFixture) OAuthConnection(context.Context, integration.OAuthSystem) (integration.OAuthConnection, error) {
	f.probes++
	return f.connection, nil
}
func (f *sourceOAuthFixture) ReconnectOAuth(_ context.Context, id string, _ integration.OAuthSystem) error {
	if id != f.connection.ID {
		panic("wrong OAuth identity")
	}
	f.logins++
	return f.failure
}

func reconnectModel(required bool) (model, *sourceOAuthFixture) {
	provider := &sourceOAuthFixture{name: "future", connection: integration.OAuthConnection{ID: "one", Label: "Future source", SignInRequired: required}}
	m := model{width: 100, height: 24, reconnect: sourceReconnectState{registry: integration.NewRegistry(provider)}, tasks: []protocol.Task{{ID: 7, Title: "ABC-123", Attention: "attention"}}, sources: []protocol.SourceStatus{{Name: "future", Status: "error", Detail: "private diagnostic"}}}
	return m, provider
}
func completeOAuthScan(t *testing.T, m model) (model, tea.Cmd) {
	t.Helper()
	scan := m.scanOAuth(true)
	if scan == nil {
		t.Fatal("scan not started")
	}
	next, cmd := m.Update(scan())
	return next.(model), cmd
}

func TestOAuthAutoLaunchIsOncePerExactConnectionAndNeverFromAmbiguousFailure(t *testing.T) {
	for _, required := range []bool{false, true} {
		m, _ := reconnectModel(required)
		m, cmd := completeOAuthScan(t, m)
		if (cmd != nil) != required || m.reconnect.busy != required || m.reconnect.attempted["future:one"] != required {
			t.Fatalf("required=%t state=%+v", required, m.reconnect)
		}
		if !required {
			continue
		}
		next, retry := m.Update(oauthResultMsg{key: "future:one", err: errors.New("private-fixture")})
		m = next.(model)
		if retry != nil || m.reconnect.busy || !m.reconnect.autoSuppressed || strings.Contains(m.err.Error(), "private-fixture") {
			t.Fatal("failed login looped or disclosed diagnostics")
		}
		m, cmd = completeOAuthScan(t, m)
		if cmd != nil || m.autoReconnect() != nil {
			t.Fatal("refresh reopened login")
		}
		m.reconnect.autoSuppressed = false
		m.reconnect.connections[0].ID = "different-connection"
		if m.autoReconnect() == nil || !m.reconnect.attempted["future:different-connection"] {
			t.Fatal("a distinct configured connection inherited another connection's attempt")
		}
	}
}

func TestOAuthAutoLaunchDefersModalAndManagedOperationsWithoutLosingIntent(t *testing.T) {
	for _, scenario := range []string{"inspect", "search", "workspace", "operation", "loading", "agents"} {
		t.Run(scenario, func(t *testing.T) {
			m, _ := reconnectModel(true)
			switch scenario {
			case "inspect":
				m.mode = "detail"
			case "search":
				m.mode = "search"
			case "workspace":
				m.mode = "workspace_edit"
			case "operation":
				m.operation = taskOperation{kind: "cleanup"}
			case "loading":
				m.loading = true
			case "agents":
				m.activeView = "agents"
			}
			m, cmd := completeOAuthScan(t, m)
			if cmd != nil || m.reconnect.busy {
				t.Fatal("login interrupted another interaction")
			}
			m.mode = ""
			m.activeView = ""
			m.loading = false
			m.operation = taskOperation{}
			if m.autoReconnect() == nil || !m.reconnect.busy {
				t.Fatal("deferred required sign-in lost")
			}
		})
	}
}

func TestOAuthReconnectPickerIsExplicitScopedAndCancellationSuppressesAutoLaunch(t *testing.T) {
	m, _ := reconnectModel(true)
	next, scan := m.Update(runeKey('R'))
	m = next.(model)
	if scan == nil || m.mode != "source_reconnect" {
		t.Fatal("Reconnect action not available")
	}
	next, cmd := m.Update(scan())
	m = next.(model)
	if cmd != nil || m.reconnect.busy || !strings.Contains(ansi.Strip(m.View()), "Reconnect") || !strings.Contains(ansi.Strip(m.View()), "Sign-in required") {
		t.Fatal("picker launched without selecting a connection")
	}
	for _, key := range []string{"n", "d", "c", "R"} {
		before := m.tasks
		next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
		m = next.(model)
		if cmd != nil || m.mode != "source_reconnect" || !reflect.DeepEqual(before, m.tasks) {
			t.Fatal("picker key fell through to task actions")
		}
	}
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if cmd != nil || m.mode != "" || !m.reconnect.autoSuppressed || m.autoReconnect() != nil || m.tasks[0].ID != 7 {
		t.Fatal("cancel launched login or changed task selection")
	}
	next, scan = m.Update(runeKey('R'))
	m = next.(model)
	next, _ = m.Update(scan())
	m = next.(model)
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if cmd == nil || !m.reconnect.busy || m.mode != "" {
		t.Fatal("explicit retry did not retain the foreground request")
	}
}

func TestOAuthReconnectIgnoresStaleRepliesAndSerializesScansAndLogins(t *testing.T) {
	m, _ := reconnectModel(true)
	scan := m.scanOAuth(true)
	if scan == nil || m.scanOAuth(true) != nil {
		t.Fatal("parallel scans were started")
	}
	next, cmd := m.Update(oauthScanMsg{generation: m.reconnect.generation - 1, connections: []integration.OAuthConnection{{ID: "stale"}}})
	m = next.(model)
	if cmd != nil || len(m.reconnect.connections) != 0 || !m.reconnect.scanning {
		t.Fatal("stale scan replaced current connection inventory")
	}
	next, cmd = m.Update(scan())
	m = next.(model)
	if cmd == nil || !m.reconnect.busy || m.scanOAuth(true) != nil {
		t.Fatal("foreground login was not serialized")
	}
	next, cmd = m.Update(oauthResultMsg{key: "stale", err: errors.New("old")})
	m = next.(model)
	if cmd != nil || !m.reconnect.busy {
		t.Fatal("stale callback finished another connection")
	}
	next, cmd = m.Update(oauthResultMsg{key: "future:one"})
	m = next.(model)
	if cmd == nil || m.reconnect.busy || !m.loading || m.reconnect.loaded {
		t.Fatal("successful verified login did not schedule automatic collection")
	}
}

func TestOAuthStatusShowsSignInRequiredWithoutReclassifyingAmbiguousErrors(t *testing.T) {
	for _, required := range []bool{false, true} {
		m, _ := reconnectModel(required)
		m.mode = "detail"
		m, _ = completeOAuthScan(t, m)
		view := ansi.Strip(m.sourceList(100))
		if strings.Contains(view, "Sign-in required") != required || !strings.Contains(view, "[R] Reconnect") {
			t.Fatalf("wrong source display %q", view)
		}
		m.sourcesExpanded = true
		if strings.Contains(ansi.Strip(m.sourceList(100)), "Sign-in required") != required {
			t.Fatal("expanded source status changed the auth diagnosis")
		}
	}
}

type oauthForegroundHarness struct {
	model
	initial tea.Cmd
}

func (m oauthForegroundHarness) Init() tea.Cmd { return m.initial }
func (m oauthForegroundHarness) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.model.Update(msg)
	m.model = next.(model)
	if _, done := msg.(oauthResultMsg); done {
		return m, tea.Quit
	}
	return m, cmd
}
func TestOAuthForegroundTerminalLifecycleUsesGenericProviderAndKeepsOtherConnectionsUntouched(t *testing.T) {
	m, selected := reconnectModel(true)
	other := &sourceOAuthFixture{name: "another", connection: integration.OAuthConnection{ID: "two", Label: "Another", SignInRequired: false}}
	m.reconnect.registry = integration.NewRegistry(selected, other)
	initial := m.scanOAuth(true)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	p := tea.NewProgram(oauthForegroundHarness{model: m, initial: initial}, tea.WithContext(ctx), tea.WithInput(strings.NewReader("")), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler())
	final, err := p.Run()
	if err != nil {
		t.Fatal(err)
	}
	got := final.(oauthForegroundHarness).model
	if selected.logins != 1 || other.logins != 0 || got.reconnect.busy || !got.loading || !got.reconnect.attempted["future:one"] {
		t.Fatal("foreground lifecycle lost its exact request or verified refresh")
	}
}

func TestOAuthReconnectPickerBoundsFutureProviderListsAndKeepsSelectionVisible(t *testing.T) {
	for _, size := range [][2]int{{100, 24}, {60, 18}, {40, 14}, {24, 12}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Setenv("TMUX", "")
			m, _ := reconnectModel(false)
			m.width, m.height = size[0], size[1]
			m.mode = "source_reconnect"
			for i := 0; i < 30; i++ {
				m.reconnect.connections = append(m.reconnect.connections, integration.OAuthConnection{Source: "future", ID: fmt.Sprint(i), Label: fmt.Sprintf("Provider %02d at a very long configured site", i)})
			}
			for i := 0; i < 27; i++ {
				next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
				m = next.(model)
			}
			view := ansi.Strip(m.View())
			assertNoWideLines(t, view, size[0])
			if lipgloss.Height(view) > size[1] || !strings.Contains(view, "› ") || !strings.Contains(view, "enter") {
				t.Fatalf("picker overflowed or hid selection/help:\n%s", view)
			}
		})
	}
}

func TestOAuthDiscoveryHonorsOriginatingDashboardCancellation(t *testing.T) {
	m, provider := reconnectModel(true)
	ctx, cancel := context.WithCancel(context.Background())
	m.reconnect.context = ctx
	scan := m.scanOAuth(true)
	cancel()
	result := scan().(oauthScanMsg)
	if provider.probes != 0 || len(result.connections) != 0 {
		t.Fatal("closed dashboard continued OAuth discovery")
	}
}
