package agentservice

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNativeStartRunnerOriginalArgumentTargetDisclosure(t *testing.T) {
	for _, field := range []string{"DataDirectory", "ConfigPath", "ListenerSocket"} {
		t.Run(field, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			guards := 0
			p := prepareNativeStart(t, m, reg, func(context.Context, func() error) error { guards++; return nil })
			d, known := p.Preview().Runner.Declaration()
			dir, err := instanceDir(reg.ID)
			listener, socketErr := socketPath(reg.ID)
			expected := map[string]string{"DataDirectory": dir, "ConfigPath": filepath.Join(dir, "config.json"), "ListenerSocket": listener}
			value := reflect.ValueOf(d).FieldByName(field)
			if !known || err != nil || socketErr != nil || !value.IsValid() || value.Kind() != reflect.String || value.String() != expected[field] {
				t.Fatal("original native runner argument target not disclosed", field)
			}
			if guards != 0 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("argument disclosure executed effects")
			}
		})
	}
}

func TestNativeStartRunnerChildUsesOriginalArgumentTargets(t *testing.T) {
	for _, kind := range []string{"relative_entrypoint", "absolute_entrypoint", "existing_log"} {
		t.Run(kind, func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			reg.Entrypoint = "relative/--config literal entry.ts"
			if kind == "absolute_entrypoint" {
				reg.Entrypoint = "/PRIVATE/original entry.ts"
			}
			dir, _ := instanceDir(reg.ID)
			if err := atomicJSON(filepath.Join(dir, "registration.json"), reg); err != nil {
				t.Fatal(err)
			}
			if kind == "existing_log" {
				if err := os.WriteFile(filepath.Join(dir, "runner.log"), []byte("original log\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			marker, host := filepath.Join(t.TempDir(), "launched"), filepath.Join(t.TempDir(), "fixture.cjs")
			quoted, _ := json.Marshal(marker)
			script := "require('node:fs').writeFileSync(" + string(quoted) + ",JSON.stringify(process.argv.slice(2)));\n"
			if err := os.WriteFile(host, []byte(script), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("RADAR_AGENT_HOST", host)
			p := prepareNativeStart(t, m, reg, allowStartGuard)
			original, known := p.Preview().Runner.Declaration()
			if !known {
				t.Fatal("original argument declaration missing")
			}
			requireStartRefusal(t, p.Execute(context.Background())) // Fixture exits before readiness.
			data, err := os.ReadFile(marker)
			var argv []string
			if err != nil || json.Unmarshal(data, &argv) != nil {
				t.Fatal("native argument fixture did not launch", err)
			}
			want := []string{"--id", original.ID, "--entrypoint", original.Entrypoint, "--data-dir", original.DataDirectory, "--config", original.ConfigPath, "--socket", original.ListenerSocket, "--workspace", original.Workspace.Path, "--workspace-id", original.Workspace.ID}
			if !reflect.DeepEqual(argv, want) || original.LogExists != (kind == "existing_log") {
				t.Fatal("native runner argv differs from original declaration")
			}
			if w.plan.calls.Load() != 1 || w.ordinary.Load() != 0 {
				t.Fatal("argv disclosure added a second executor")
			}
			current, err := load(reg.ID)
			if err != nil || !current.Desired {
				t.Fatal("late readiness refusal rolled back accepted intent", err)
			}
			if got, ok := p.Preview().Runner.Declaration(); !ok || got != original {
				t.Fatal("attempt changed original argument disclosure")
			}
			requireStartRefusal(t, p.Execute(context.Background()))
			raw, err := json.Marshal(p.Preview())
			for _, private := range []string{original.DataDirectory, original.ConfigPath, original.ListenerSocket, original.Entrypoint} {
				if err != nil || strings.Contains(string(raw), private) {
					t.Fatal("argument targets leaked to JSON", err)
				}
			}
		})
	}
}
