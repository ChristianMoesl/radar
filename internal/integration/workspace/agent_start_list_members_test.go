package workspace

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"radar/internal/protocol"
)

type ambiguousStartListingRunner struct {
	*recreationRunner
	prefix string
}

func (r ambiguousStartListingRunner) Run(ctx context.Context, cwd, name string, args ...string) (string, error) {
	output, err := r.recreationRunner.Run(ctx, cwd, name, args...)
	if err == nil && name == "sbx" && len(args) == 2 && args[0] == "ls" && args[1] == "--json" {
		output = strings.Replace(output, "{", "{"+r.prefix+",", 1)
	}
	return output, err
}

func TestAgentWorkspaceStartAmbiguousListMembersRefuseAdmissionAndObservation(t *testing.T) {
	for _, prefix := range []struct{ name, member string }{
		{"name", `"name":"PRIVATE-other"`},
		{"id", `"id":"PRIVATE-replacement"`},
		{"status", `"status":"stopped"`},
		{"escaped_id", `"i\u0064":"PRIVATE-replacement"`},
		{"case_id", `"ID":"PRIVATE-replacement"`},
		{"unicode_status", `"ſtatus":"stopped"`},
	} {
		for _, phase := range []string{"capture", "admission", "observation"} {
			t.Run(prefix.name+"/"+phase, func(t *testing.T) {
				options, req, base := workspaceStartPlanFixture(t)
				runner := ambiguousStartListingRunner{recreationRunner: base, prefix: prefix.member}
				if phase == "capture" {
					effects := workspaceStartEffects(base)
					p, err := captureAgentWorkspaceStart(context.Background(), runner, func() (CreateOptions, error) { return *options, nil }, req)
					if err == nil || p != nil {
						t.Fatal("ambiguous list admitted native capture")
					}
					assertWorkspaceStartNoEffects(t, base, effects)
					return
				}
				p := mustWorkspaceStartPlan(t, options, req, base)
				if phase == "observation" {
					if _, err := p.Execute(context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error { return nil }); err != nil {
						t.Fatal("clean native attempt refused", err)
					}
				}
				p.capture.runner = runner
				effects := workspaceStartEffects(base)
				calls := len(base.calls)
				if phase == "admission" {
					requireWorkspaceStartRefusal(t, p, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
						t.Error("ambiguous identity crossed native admission")
						return nil
					})
					copy := p
					requireWorkspaceStartRefusal(t, copy, context.Background(), func(context.Context, protocol.AgentWorkspaceBinding) error {
						t.Fatal("ambiguous refusal restored admission")
						return nil
					})
					e := p.ObserveSandboxRuntime(context.Background())
					if e.SameFor(req.Expected.Sandbox, e) {
						t.Fatal("pre-effect refusal gained observation authority")
					}
				} else {
					e := p.ObserveSandboxRuntime(context.Background())
					if e.SameFor(req.Expected.Sandbox, e) {
						t.Fatal("ambiguous listing became running-original-lifetime evidence")
					}
					if raw, err := json.Marshal(e); err != nil || string(raw) != "{}" {
						t.Fatal("private runtime evidence serialized")
					}
					for _, call := range base.calls[calls:] {
						if call.name != "sbx" || len(call.args) != 2 || call.args[0] != "ls" || call.args[1] != "--json" {
							t.Fatal("observer performed fallback or an effect")
						}
					}
				}
				assertWorkspaceStartNoEffects(t, base, effects)
			})
		}
	}
}

func TestAgentWorkspaceStartAmbiguousPortMembersAreUnavailable(t *testing.T) {
	for _, member := range []string{
		`"host_ip":"0.0.0.0"`,
		`"host_port":4000`,
		`"sandbox_port":9000`,
		`"protocol":"udp4"`,
		`"HOST_IP":"0.0.0.0"`,
		`"ho\u0073t_ip":"0.0.0.0"`,
	} {
		raw := `[{` + member + `,"host_ip":"127.0.0.1","host_port":3000,"sandbox_port":8080,"protocol":"tcp4"}]`
		if _, err := parseSandboxPortsJSON([]byte(raw)); err == nil {
			t.Error("ambiguous port exposure became native policy evidence")
		}
	}
	if rows, err := parseSandboxPortsJSON([]byte(`[{"host_ip":"127.0.0.1","host_port":3000,"sandbox_port":8080,"protocol":"tcp4","future":{"enabled":true}}]`)); err != nil || len(rows) != 1 || rows[0].HostIP != "127.0.0.1" || rows[0].Protocol != "tcp4" {
		t.Fatal("valid extended native port row refused", err)
	}
}
