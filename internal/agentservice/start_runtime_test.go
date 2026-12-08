package agentservice

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"radar/internal/agentruntime"
)

func TestNativeStartOriginalSuppliedRuntimeDisclosureIsEffectFree(t *testing.T) {
	for _, host := range []string{"", "/PRIVATE/original runner.js"} {
		t.Run(map[bool]string{true: "supplied", false: "override"}[host == ""], func(t *testing.T) {
			reg, m, w := nativeStartPlanFixture(t)
			t.Setenv("RADAR_AGENT_HOST", host)
			guards := 0
			p := prepareNativeStart(t, m, reg, func(context.Context, func() error) error { guards++; return nil })
			d, known := p.Preview().Runner.Declaration()
			value := reflect.ValueOf(d).FieldByName("SuppliedRuntime")
			if !known || !value.IsValid() || value.Kind() != reflect.String {
				t.Fatal("original supplied runtime materialization target not disclosed")
			}
			target := value.String()
			if host == "" {
				root, _ := Root()
				relative, err := filepath.Rel(filepath.Join(root, ".runtime"), target)
				parts := strings.Split(relative, string(filepath.Separator))
				if err != nil || len(parts) != 4 || len(parts[0]) != 64 || filepath.Join(parts[1:]...) != filepath.Join("dist", "src", "runner.js") {
					t.Fatal("wrong original content-addressed runtime target")
				}
			} else if target != "" {
				t.Fatal("override claims supplied materialization")
			}
			root, _ := Root()
			if _, err := os.Lstat(filepath.Join(root, ".runtime")); !os.IsNotExist(err) || guards != 0 || w.plan.calls.Load() != 0 || w.ordinary.Load() != 0 {
				t.Fatal("runtime disclosure materialized or executed effects", err)
			}
		})
	}
}

func TestNativeStartHostCommandMaterializesOriginalRuntimeRoot(t *testing.T) {
	for _, kind := range []string{"retained", "ordinary", "override"} {
		t.Run(kind, func(t *testing.T) {
			original, replacement := t.TempDir(), t.TempDir()
			for _, root := range []string{original, replacement} {
				if err := os.Chmod(root, 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("RADAR_AGENT_ROOT", replacement)
			t.Setenv("RADAR_AGENT_HOST", "")
			if kind == "override" {
				t.Setenv("RADAR_AGENT_HOST", "/PRIVATE/original runner.js")
			}
			selected, err := selectHostCommand()
			if err != nil {
				t.Fatal(err)
			}
			root, wantRoot := original, original
			if kind == "ordinary" {
				root, wantRoot = "", replacement
			}
			command, args, err := hostCommand(&selected, root)
			if err != nil || command != selected.node || len(args) != 1 {
				t.Fatal("original runtime selection failed", err)
			}
			if kind != "override" {
				want, err := agentruntime.RunnerPath(wantRoot)
				if err != nil || args[0] != want {
					t.Fatal("materialization adopted ambient root", err)
				}
				if info, err := os.Stat(want); err != nil || !info.Mode().IsRegular() {
					t.Fatal("declared supplied runtime not materialized", err)
				}
			} else if args[0] != selected.override {
				t.Fatal("override was replaced by supplied runner")
			}
			for _, candidate := range []string{original, replacement} {
				if kind == "override" || candidate != wantRoot {
					if _, err := os.Lstat(filepath.Join(candidate, ".runtime")); !os.IsNotExist(err) {
						t.Fatal("unapproved runtime root was materialized", err)
					}
				}
			}
		})
	}
}

func TestNativeStartChildUsesOriginalSuppliedRuntime(t *testing.T) {
	reg, m, w := nativeStartPlanFixture(t)
	bin, marker := t.TempDir(), filepath.Join(t.TempDir(), "argv")
	if err := os.WriteFile(filepath.Join(bin, "node"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$RADAR_TEST_ARGV\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("RADAR_AGENT_HOST", "")
	t.Setenv("RADAR_TEST_ARGV", marker)
	p := prepareNativeStart(t, m, reg, allowStartGuard)
	original, _ := p.Preview().Runner.Declaration()
	requireStartRefusal(t, p.Execute(context.Background())) // Fixture exits before readiness.
	data, err := os.ReadFile(marker)
	argv := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	want := []string{original.SuppliedRuntime, "--id", original.ID, "--entrypoint", original.Entrypoint, "--data-dir", original.DataDirectory, "--config", original.ConfigPath, "--socket", original.ListenerSocket, "--workspace", original.Workspace.Path, "--workspace-id", original.Workspace.ID}
	if err != nil || !reflect.DeepEqual(argv, want) || w.plan.calls.Load() != 1 || w.ordinary.Load() != 0 {
		t.Fatal("native child did not use original supplied runtime", err)
	}
	if info, err := os.Stat(original.SuppliedRuntime); err != nil || !info.Mode().IsRegular() {
		t.Fatal("native materialization missed declared target", err)
	}
	current, err := load(reg.ID)
	if err != nil || !current.Desired {
		t.Fatal("readiness failure rolled back accepted intent", err)
	}
	requireStartRefusal(t, p.Execute(context.Background()))
	if d, known := p.Preview().Runner.Declaration(); !known || d != original {
		t.Fatal("runtime attempt refreshed disclosure")
	}
}
