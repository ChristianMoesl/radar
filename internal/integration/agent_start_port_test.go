package integration

import (
	"encoding/json"
	"sync"
	"testing"

	"radar/internal/protocol"
)

func TestAgentStartPortPreviewOriginalImmutablePolicy(t *testing.T) {
	input := []AgentStartPort{{3000, 8080}, {65535, 1}}
	p, err := NewAgentStartPortPreview(input)
	b := protocol.AgentWorkspaceBinding{Mode: "sbx", Sandbox: "fixture"}
	if err != nil || !p.ValidFor(b) || p.Count() != 2 || p.RetainedBytes() < 1024+32*p.Count() {
		t.Fatal("missing bounded snapshot", err)
	}
	input[0] = AgentStartPort{1, 1}
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				got, ok := p.Port(0)
				if !ok || got != (AgentStartPort{3000, 8080}) {
					t.Error("mutable evidence")
				}
				got.HostPort = 1
			}
		}()
	}
	wg.Wait()
	for _, i := range []int{-1, 2, 100} {
		if got, ok := p.Port(i); ok || got != (AgentStartPort{}) {
			t.Fatal("unbounded indexed access")
		}
	}
	raw, _ := json.Marshal(p)
	if string(raw) != "{}" {
		t.Fatal("private data serialized")
	}
	var zero AgentStartPortPreview
	if zero.ValidFor(b) || zero.RetainedBytes() != 0 || !zero.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local"}) {
		t.Fatal("unknown/known local confused")
	}
	empty, err := NewAgentStartPortPreview(nil)
	if err != nil || !empty.ValidFor(b) || empty.Count() != 0 || empty.RetainedBytes() <= 0 || p.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local"}) || empty.ValidFor(protocol.AgentWorkspaceBinding{Mode: "sbx", Sandbox: "unsafe name"}) || empty.ValidFor(protocol.AgentWorkspaceBinding{Mode: "unknown"}) {
		t.Fatal("empty/invalid binding evidence confused")
	}
}
func TestAgentStartPortPreviewRefusesUnsafePolicy(t *testing.T) {
	for _, ports := range [][]AgentStartPort{{{0, 1}}, {{1, 0}}, {{-1, 1}}, {{65536, 1}}, {{1, 65536}}, {{1, 1}, {1, 2}}, {{2, 1}, {1, 2}}, make([]AgentStartPort, 4097)} {
		if p, err := NewAgentStartPortPreview(ports); err == nil || p.Count() != 0 || p.RetainedBytes() != 0 {
			t.Fatal("unsafe policy admitted")
		}
	}
	bound := make([]AgentStartPort, 4096)
	for i := range bound {
		bound[i] = AgentStartPort{i + 1, 1}
	}
	if _, err := NewAgentStartPortPreview(bound); err != nil {
		t.Fatal("finite bound refused", err)
	}
}
