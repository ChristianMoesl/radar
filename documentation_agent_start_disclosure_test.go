package radar_test

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"radar"
	"radar/internal/integration"
	"radar/internal/protocol"
)

func TestDocumentationAgentStartDisclosureInventory(t *testing.T) {
	doc, err := radar.Read("docs/guarded-agent-start-disclosure.md")
	if err != nil {
		t.Fatal(err)
	}
	// Keep the audit tied to the actual private contracts, not another manually
	// maintained field list. This checks coverage, not effect completeness or
	// permission to serialize these structs into a public startup response.
	for _, tc := range []struct {
		heading string
		typeOf  reflect.Type
	}{
		{"## Private preview fields", reflect.TypeFor[integration.AgentStartPreview]()},
		{"## Runner selectors", reflect.TypeFor[integration.AgentStartRunnerDeclaration]()},
	} {
		t.Run(tc.typeOf.Name(), func(t *testing.T) {
			_, section, ok := strings.Cut(doc.Content, tc.heading+"\n")
			if !ok {
				t.Fatal("missing inventory section", tc.heading)
			}
			section, _, _ = strings.Cut(section, "\n## ")
			seen := map[string]bool{}
			for _, line := range strings.Split(section, "\n") {
				field, ok := strings.CutPrefix(line, "| `")
				if !ok {
					continue
				}
				field, detail, ok := strings.Cut(field, "` | ")
				if !ok || strings.Trim(detail, " |") == "" {
					t.Fatalf("malformed inventory row %q", line)
				}
				if _, ok := tc.typeOf.FieldByName(field); !ok || seen[field] {
					t.Errorf("unknown or duplicate %s field %q", tc.typeOf.Name(), field)
				}
				seen[field] = true
			}
			for i := 0; i < tc.typeOf.NumField(); i++ {
				if field := tc.typeOf.Field(i); field.IsExported() && !seen[field.Name] {
					t.Errorf("private disclosure inventory omits %s.%s", tc.typeOf.Name(), field.Name)
				}
			}
		})
	}
	for _, want := range []string{
		"schema " + strconv.Itoa(protocol.DiagnosticsVersion), "`runtime_controls:false`",
		"not proof that every native effect is disclosed", "not public fields",
		"known empty", "unknown", "complete finite public effect view",
		"fresh exact-target user consent", "independently grounded resource outcomes",
		"separate shutdown/partial-failure design", "No automatic replay or retry",
		"commands, paths, note titles and registry records may be sensitive",
		"complete canonical startup request", "ValidDiagnosticAgentStartRequest",
		"without echoing paths, I/O or consuming admission",
		"Wire-shape validation alone", "not registered-path attestation",
		"(guarded-agent-start.md)", "(guarded-agent-runner.md)",
	} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("disclosure audit omits boundary %q", want)
		}
	}
	guide, err := radar.Read("docs/guarded-agent-start.md")
	if err != nil || !strings.Contains(guide.Content, "(guarded-agent-start-disclosure.md)") {
		t.Fatal("startup guide must link the current coverage audit", err)
	}
	for _, stale := range []string{
		"Remaining note/worktree/branch/registry effects",
		"remaining\nnote/worktree/branch/registry effects still require complete disclosure",
		"remaining note/worktree/branch/registry effects",
		"Complete port effects, readiness/setup,",
		"Remaining note/registry effects",
		"Remaining registry\npolicy",
		"Remaining complete registry\npolicy disclosure",
	} {
		if strings.Contains(guide.Content, stale) {
			t.Errorf("obsolete private-disclosure blocker remains: %q", stale)
		}
	}
}

func TestDocumentationNativeStartupListenerDirectoryPolicy(t *testing.T) {
	for _, path := range []string{"docs/guarded-agent-runner.md", "docs/guarded-agent-start-disclosure.md"} {
		doc, err := radar.Read(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"`ListenerSocket`", "`socket.EnsureDir`", "`os.MkdirAll`", "0700",
			"missing ancestors", "existing permissions", "symlinks",
			"not directory identity", "not listener creation", "no rollback",
		} {
			if !strings.Contains(doc.Content, want) {
				t.Errorf("%s omits native listener directory effect boundary %q", path, want)
			}
		}
	}
}

func TestDocumentationNativeStartupRegistrationRewritePolicy(t *testing.T) {
	for _, path := range []string{"docs/guarded-agent-runner.md", "docs/guarded-agent-start-disclosure.md"} {
		doc, err := radar.Read(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"`DataDirectory`", "`registration.json`", "`Desired`", "Desired=true",
			"already true", "unknown private extensions", "0600", "`.agent-*`",
			"rename", "retry", "no rollback", "not a new stored selector",
		} {
			if !strings.Contains(doc.Content, want) {
				t.Errorf("%s omits native registration rewrite boundary %q", path, want)
			}
		}
	}
}

func TestDocumentationRetainedNodeBootstrapBoundary(t *testing.T) {
	doc, err := radar.Read("docs/guarded-agent-runner.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Retained Node bootstrap boundary", "`NODE_OPTIONS`", "`NODE_PATH`",
		"nonempty value", "Empty or unset", "ordinary lifecycle still inherits",
		"pins both values empty", "not a complete environment", "no override values",
		"provider\ncredential files", "no rollback, replay or automatic retry",
		"fresh exact-target consent/outcomes", "runtime_controls:false",
	} {
		if !strings.Contains(doc.Content, want) {
			t.Errorf("missing retained Node bootstrap boundary %q", want)
		}
	}
}

func TestDocumentationStagedAgentStartEffectSummary(t *testing.T) {
	doc, err := radar.Read("docs/guarded-agent-start-disclosure.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(doc.Content, "## Staged finite effect summary\n")
	if !ok {
		t.Fatal("missing staged effect summary boundary")
	}
	shape := reflect.TypeFor[protocol.DiagnosticAgentStartEffects]()
	seen := map[string]bool{}
	for _, line := range strings.Split(section, "\n") {
		field, ok := strings.CutPrefix(line, "| `")
		if !ok {
			continue
		}
		field, detail, ok := strings.Cut(field, "` | ")
		if !ok || strings.Trim(detail, " |") == "" {
			t.Fatalf("malformed summary row %q", line)
		}
		if _, ok := shape.FieldByName(field); !ok || seen[field] {
			t.Errorf("unknown or duplicate effect summary field %q", field)
		}
		seen[field] = true
	}
	for i := 0; i < shape.NumField(); i++ {
		if !seen[shape.Field(i).Name] {
			t.Errorf("missing staged effect summary field %s", shape.Field(i).Name)
		}
	}
	for _, want := range []string{"not complete effect disclosure or consent", "same-count command replacements", "without I/O, native execution", "consuming/replacing retained admission", "schema 44 transport remain unchanged", "missing/null", "exact original summary", "PortUnpublications", "No digest or summary"} {
		if !strings.Contains(section, want) {
			t.Errorf("missing finite-summary boundary %q", want)
		}
	}
}
