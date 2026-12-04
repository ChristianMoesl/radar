package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"radar/internal/app"
	"radar/internal/integration"
	"radar/internal/protocol"
)

type oauthScanMsg struct {
	generation  uint64
	connections []integration.OAuthConnection
}
type oauthResultMsg struct {
	key string
	err error
}

type sourceReconnectState struct {
	context                                context.Context
	registry                               integration.Registry
	connections                            []integration.OAuthConnection
	attempted                              map[string]bool
	problems                               map[string]string
	signature                              string
	generation                             uint64
	loaded, scanning, busy, autoSuppressed bool
	active                                 string
	cursor                                 int
}

func oauthKey(connection integration.OAuthConnection) string {
	return connection.Source + ":" + connection.ID
}

func (m *model) scanOAuth(force bool) tea.Cmd {
	s := &m.reconnect
	if s.scanning || s.busy || len(s.registry.OAuthSources()) == 0 {
		return nil
	}
	var statuses []protocol.SourceStatus
	for _, name := range s.registry.OAuthSources() {
		for _, status := range m.sources {
			if status.Name == name {
				status.SourceRefCount = 0
				statuses = append(statuses, status)
			}
		}
	}
	data, _ := json.Marshal(statuses)
	signature := string(data)
	if !force && s.loaded && signature == s.signature {
		return m.autoReconnect()
	}
	s.signature, s.scanning = signature, true
	s.generation++
	generation, registry := s.generation, s.registry
	parent := s.context
	if parent == nil {
		parent = context.Background()
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, 60*time.Second)
		defer cancel()
		return oauthScanMsg{generation: generation, connections: registry.OAuthConnections(ctx, integration.OAuthCommands{})}
	}
}

func (m *model) autoReconnect() tea.Cmd {
	s := &m.reconnect
	if s.busy || s.scanning || s.autoSuppressed || m.mode != "" || m.activeView != "" || m.hasActiveOperation() || m.loading {
		return nil
	}
	for _, connection := range s.connections {
		if connection.SignInRequired && !s.attempted[oauthKey(connection)] {
			return m.startReconnect(connection, true)
		}
	}
	return nil
}

func (m *model) startReconnect(connection integration.OAuthConnection, automatic bool) tea.Cmd {
	s := &m.reconnect
	if s.busy || m.hasActiveOperation() {
		return nil
	}
	if s.attempted == nil {
		s.attempted = map[string]bool{}
	}
	key := oauthKey(connection)
	s.attempted[key], s.busy, s.active = true, true, key
	m.mode, m.err, m.message = "", nil, ""
	registry := s.registry
	parent := s.context
	if parent == nil {
		parent = context.Background()
	}
	command := &oauthForeground{run: func(system integration.OAuthSystem) error {
		ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
		defer cancel()
		return registry.ReconnectOAuth(ctx, connection, automatic, system)
	}}
	return tea.Exec(command, func(err error) tea.Msg { return oauthResultMsg{key: key, err: err} })
}

type oauthForeground struct {
	run            func(integration.OAuthSystem) error
	stdin          io.Reader
	stdout, stderr io.Writer
}

func (c *oauthForeground) Run() error {
	return c.run(integration.OAuthCommands{Stdin: c.stdin, Stdout: c.stdout, Stderr: c.stderr})
}
func (c *oauthForeground) SetStdin(in io.Reader)   { c.stdin = in }
func (c *oauthForeground) SetStdout(out io.Writer) { c.stdout = out }
func (c *oauthForeground) SetStderr(out io.Writer) { c.stderr = out }

func (m model) updateSourceReconnect(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := &m.reconnect
	switch msg.String() {
	case "esc", "backspace":
		m.mode, s.autoSuppressed = "", true
	case "q", "ctrl+c":
		return m, tea.Quit
	case "j", "down", "ctrl+n":
		s.cursor = min(s.cursor+1, max(0, len(s.connections)-1))
	case "k", "up", "ctrl+p":
		s.cursor = max(0, s.cursor-1)
	case "enter":
		if !s.scanning && s.cursor >= 0 && s.cursor < len(s.connections) {
			cmd := m.startReconnect(s.connections[s.cursor], false)
			return m, cmd
		}
	}
	return m, nil
}

func (m model) sourceReconnectScreen() string {
	width := m.contentWidth()
	heading := titleStyle.Render(truncateLine("Reconnect an OAuth source", width))
	footer := wrappedHelp("↑/k ↓/j select • enter Reconnect • esc back • q quit", width)
	rows, separator, overhead := 10, "\n\n", 3
	if m.height > 0 {
		available := m.height - m.frameHeight()
		if available < lipgloss.Height(heading)+lipgloss.Height(footer)+4 {
			footer = wrappedHelp("↑↓ • enter Reconnect • esc back", width)
			separator, overhead = "\n", 1
			if available < lipgloss.Height(heading)+lipgloss.Height(footer)+2 {
				footer = wrappedHelp("enter • esc", width)
			}
		}
		rows = max(1, available-lipgloss.Height(heading)-lipgloss.Height(footer)-overhead)
	}
	empty := "No eligible OAuth connection; check configuration and CLI availability."
	if m.reconnect.scanning {
		empty = "Checking configured connections…"
	}
	var labels []string
	for _, connection := range m.reconnect.connections {
		label := connection.Label + " — Reconnect"
		if connection.SignInRequired {
			label += " · Sign-in required"
		}
		if problem := m.reconnect.problems[oauthKey(connection)]; problem != "" {
			label += " · " + problem
		}
		labels = append(labels, label)
	}
	body := selectionView(labels, m.reconnect.cursor, 0, rows, width, empty)
	return m.renderFrame(strings.Join([]string{heading, body, footer}, separator), width)
}

func (m model) oauthRequired(name string) bool {
	for _, connection := range m.reconnect.connections {
		if connection.Source == name && connection.SignInRequired {
			return true
		}
	}
	return false
}

func (m model) oauthHint() string {
	if len(m.reconnect.connections) != 0 {
		return "  [R] Reconnect"
	}
	return ""
}

func newSourceReconnectState() sourceReconnectState {
	return sourceReconnectState{registry: app.DefaultIntegrations()}
}

func (m *model) oauthResult(msg oauthResultMsg) tea.Cmd {
	s := &m.reconnect
	if !s.busy || s.active != msg.key {
		return nil
	}
	s.busy, s.active = false, ""
	if msg.err != nil {
		if s.problems == nil {
			s.problems = map[string]string{}
		}
		// The registry sanitizes provider diagnostics. Keep the error across
		// normal watch replies; another source's recovery cannot dismiss it.
		s.problems[msg.key] = "Sign-in did not complete; Reconnect to retry"
		m.err = fmt.Errorf("OAuth sign-in or identity verification did not complete; press R to Reconnect")
		s.autoSuppressed = true
		return nil
	}
	delete(s.problems, msg.key)
	s.loaded = false
	m.loading = true
	return m.fetch("refresh")
}
