package scripts_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestMacOSCIRunsFullSuppliedRuntimePackage(t *testing.T) {
	data, err := os.ReadFile("../.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			RunsOn          string `yaml:"runs-on"`
			ContinueOnError bool   `yaml:"continue-on-error"`
			Steps           []struct {
				Name            string
				Run             string
				If              string
				ContinueOnError bool `yaml:"continue-on-error"`
			}
		}
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	job, ok := workflow.Jobs["macos-notifier"]
	if !ok || job.RunsOn != "macos-latest" || job.ContinueOnError {
		t.Fatal("runtime qualification must use the required native macOS job")
	}
	found := false
	for _, step := range job.Steps {
		if step.Name != "Test installation and integration defaults on macOS" {
			continue
		}
		if found || step.If != "" || step.ContinueOnError {
			t.Fatal("native runtime package qualification must not be duplicated, conditional or optional")
		}
		found = true
		args := strings.Fields(step.Run)
		// Match make test's process-launch bounds and real-Git suite budget.
		prefix := []string{"go", "test", "-p", "2", "-timeout", "25m"}
		if len(args) <= len(prefix) || !slices.Equal(args[:len(prefix)], prefix) {
			t.Fatal("native package qualification must execute bounded go test directly")
		}
		for _, arg := range args[len(prefix):] {
			if !strings.HasPrefix(arg, "./") {
				t.Fatal("native package qualification must remain unfiltered, without ignored failures")
			}
		}
		if !slices.Contains(args[len(prefix):], "./internal/agentruntime") {
			t.Fatal("native macOS qualification omits standalone supplied-runtime safety regressions")
		}
	}
	if !found {
		t.Fatal("native macOS package qualification is missing")
	}
}
