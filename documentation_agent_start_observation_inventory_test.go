package radar_test

import (
	"reflect"
	"strings"
	"testing"

	"radar"
	"radar/internal/integration"
	"radar/internal/protocol"
)

// Derive the field set from the staged wire type, not a separately maintained
// count: a future field must add a truthful row rather than silently outgrowing
// the approval/outcome inventory. Positive vocabularies use native constants.
func TestDocumentationAgentStartupStagedObservationInventory(t *testing.T) {
	doc, err := radar.Read("docs/guarded-agent-start-disclosure.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(doc.Content, "### Staged observation inventory\n")
	if !ok {
		t.Fatal("missing complete source-backed staged observation inventory")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	rows := map[string]string{}
	for _, line := range strings.Split(section, "\n") {
		columns := strings.Split(line, "|")
		if len(columns) != 5 {
			continue
		}
		key := strings.TrimSpace(columns[1])
		if !strings.HasPrefix(key, "`") || !strings.HasSuffix(key, "`") {
			continue
		}
		key = strings.Trim(key, "`")
		if _, duplicate := rows[key]; duplicate {
			t.Fatalf("duplicate observation row %q", key)
		}
		rows[key] = line
	}
	typ := reflect.TypeOf(protocol.DiagnosticAgentStartObservation{})
	unknown := reflect.ValueOf(protocol.UnknownDiagnosticAgentStartObservation())
	vocabulary := map[string][]string{
		"evidence":             {"bounded_native_start_reads"},
		"registration":         {string(integration.AgentStartRegistrationDesired), string(integration.AgentStartRegistrationOriginal)},
		"runner":               {string(integration.AgentStartRunnerPresent), string(integration.AgentStartRunnerAbsent)},
		"runner_log":           {string(integration.AgentStartRunnerLogOriginal), string(integration.AgentStartRunnerLogCreated), string(integration.AgentStartRunnerLogAbsent)},
		"shared_directory":     {string(integration.AgentStartSharedDirectoryPresent)},
		"registry":             {string(integration.AgentStartRegistryFinalPresent)},
		"listener_directory":   {string(integration.AgentStartListenerDirectoryPresent)},
		"note_link":            {string(integration.AgentStartNoteLinkPresent)},
		"worktree_directories": {string(integration.AgentStartWorktreeDirectoriesPresent)},
		"sandbox_runtime":      {string(integration.AgentStartSandboxRuntimeOriginalRunning)},
		"observed_at":          {"RFC3339Nano"},
	}
	if len(rows) != typ.NumField() || len(vocabulary) != typ.NumField() {
		t.Fatal("inventory differs from the actual staged observation type")
	}
	for field := range typ.NumField() {
		name, _, _ := strings.Cut(typ.Field(field).Tag.Get("json"), ",")
		row, present := rows[name]
		if !present {
			t.Errorf("missing staged observation row %q", name)
			continue
		}
		values := append([]string(nil), vocabulary[name]...)
		if value := unknown.Field(field).String(); value != "" {
			values = append(values, value)
		}
		for _, value := range values {
			if !strings.Contains(row, "`"+value+"`") {
				t.Errorf("row %q omits native/unknown vocabulary %q", name, value)
			}
		}
	}
	for _, want := range []string{"not enabled startup routing", "not complete exact-effect disclosure", "original planned final normalized record", "post-attempt acquisition", "not Git checkout", "nonzero original worktree count", "No private selectors", "native handler error", "cancellation/expiry", "schema 44", "runtime_controls:false", "restart/shutdown"} {
		if !strings.Contains(section, want) {
			t.Errorf("inventory omits qualification %q", want)
		}
	}
}
