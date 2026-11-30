package integration

import (
	"encoding/json"
	"sync"
	"testing"

	"radar/internal/protocol"
)

func TestAgentStartPortPreviewOriginalImmutablePolicy(t *testing.T) {
	input := []AgentStartPort{{3000, 8080}, {65535, 1}}
	p, err := NewAgentStartPortPreview(input, nil)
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
	empty, err := NewAgentStartPortPreview(nil, nil)
	if err != nil || !empty.ValidFor(b) || empty.Count() != 0 || empty.RetainedBytes() <= 0 || p.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local"}) || empty.ValidFor(protocol.AgentWorkspaceBinding{Mode: "sbx", Sandbox: "unsafe name"}) || empty.ValidFor(protocol.AgentWorkspaceBinding{Mode: "unknown"}) {
		t.Fatal("empty/invalid binding evidence confused")
	}
}
func TestAgentStartPortPreviewRefusesUnsafePolicy(t *testing.T) {
	for _, ports := range [][]AgentStartPort{{{0, 1}}, {{1, 0}}, {{-1, 1}}, {{65536, 1}}, {{1, 65536}}, {{1, 1}, {1, 2}}, {{2, 1}, {1, 2}}, make([]AgentStartPort, 4097)} {
		if p, err := NewAgentStartPortPreview(ports, nil); err == nil || p.Count() != 0 || p.RetainedBytes() != 0 {
			t.Fatal("unsafe policy admitted")
		}
	}
	bound := make([]AgentStartPort, 4096)
	for i := range bound {
		bound[i] = AgentStartPort{i + 1, 1}
	}
	if _, err := NewAgentStartPortPreview(bound, nil); err != nil {
		t.Fatal("finite bound refused", err)
	}
}

func TestAgentStartPortChangesImmutableBoundedAndPrivate(t *testing.T) {
	changes := []AgentStartPortChange{{HostPort: 3000, SandboxPort: 8080, Protocol: "tcp6"}, {Publish: true, HostPort: 3000, SandboxPort: 8080, Protocol: "tcp4"}}
	p, err := NewAgentStartPortPreview([]AgentStartPort{{3000, 8080}}, changes)
	if err != nil || p.ChangeCount() != 2 || p.RetainedBytes() < 1024+4*(64+2*128) {
		t.Fatal("changes missing/unbudgeted", err)
	}
	changes[0].Protocol = "udp6"
	changes[1].Publish = false
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				got, ok := p.Change(0)
				if !ok || got.Protocol != "tcp6" || got.Publish {
					t.Error("mutable original command selector")
				}
				got.Protocol = "udp4"
			}
		}()
	}
	wg.Wait()
	for _, i := range []int{-1, 2, 100} {
		if c, ok := p.Change(i); ok || c != (AgentStartPortChange{}) {
			t.Fatal("unbounded inspection")
		}
	}
	if p.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local"}) {
		t.Fatal("local admitted port mutation")
	}
	raw, _ := json.Marshal(p)
	if string(raw) != "{}" {
		t.Fatal("changes serialized")
	}
	for _, bad := range [][]AgentStartPortChange{{{HostPort: 0, SandboxPort: 8080, Protocol: "tcp4"}}, {{HostPort: 3000, SandboxPort: 65536, Protocol: "tcp4"}}, {{Publish: true, HostPort: 3000, SandboxPort: 8080, Protocol: "udp4"}}, {{HostPort: 3000, SandboxPort: 8080, Protocol: "private"}}, {{HostPort: 3000, SandboxPort: 8080, Protocol: "tcp4"}, {HostPort: 3000, SandboxPort: 8080, Protocol: "tcp4"}}, make([]AgentStartPortChange, 4097)} {
		if p, err := NewAgentStartPortPreview(nil, bad); err == nil || p.ChangeCount() != 0 || p.RetainedBytes() != 0 {
			t.Fatal("invalid change disclosure admitted")
		}
	}
}

func TestAgentStartPortChangesRefuseInconsistentPolicyAndOrder(t *testing.T) {
	publish := AgentStartPortChange{Publish: true, HostPort: 3000, SandboxPort: 8080, Protocol: "tcp4"}
	remove := publish
	remove.Publish = false
	if _, err := NewAgentStartPortPreview(nil, []AgentStartPortChange{publish}); err == nil {
		t.Fatal("publish outside original desired policy admitted")
	}
	if _, err := NewAgentStartPortPreview([]AgentStartPort{{3000, 8080}}, []AgentStartPortChange{publish, remove}); err == nil {
		t.Fatal("non-native publication/removal order admitted")
	}
	onlyRemoval, err := NewAgentStartPortPreview(nil, []AgentStartPortChange{remove})
	if err != nil || onlyRemoval.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local"}) {
		t.Fatal("local removal admitted", err)
	}
}
