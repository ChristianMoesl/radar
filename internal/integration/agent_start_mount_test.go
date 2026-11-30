package integration

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"radar/internal/protocol"
)

func TestAgentStartMountPreviewExactImmutableValues(t *testing.T) {
	original := []AgentStartMount{{Path: "/fixture/workspace"}, {Path: "/fixture/read only", ReadOnly: true}, {Path: "/fixture/read-write"}}
	p, err := NewAgentStartMountPreview(original)
	if err != nil || p.Count() != len(original) || p.RetainedBytes() < 1024 {
		t.Fatal("missing bounded original snapshot", err)
	}
	b := protocol.AgentWorkspaceBinding{Mode: "sbx", Sandbox: "fixture-sandbox", Path: original[0].Path}
	if !p.ValidFor(b) {
		t.Fatal("matching exact primary refused")
	}
	want := append([]AgentStartMount(nil), original...)
	original[0].Path = "/private/replacement"
	original[1].ReadOnly = false
	for i, expected := range want {
		got, ok := p.Mount(i)
		if !ok || got != expected {
			t.Fatal("caller slice changed original evidence", i)
		}
		got.Path = "private"
		got.ReadOnly = !got.ReadOnly
		if again, _ := p.Mount(i); again != expected {
			t.Fatal("returned value changed evidence")
		}
	}
	for _, i := range []int{-1, p.Count(), int(^uint(0) >> 1)} {
		if got, ok := p.Mount(i); ok || got != (AgentStartMount{}) {
			t.Fatal("out of bounds inspection")
		}
	}
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				copy := p
				m, ok := copy.Mount(i % p.Count())
				if !ok || m != want[i%p.Count()] {
					t.Error("concurrent immutable inspection changed")
				}
			}
		}()
	}
	wg.Wait()
	raw, _ := json.Marshal(p)
	if string(raw) != "{}" {
		t.Fatal("private mount snapshot serialized", string(raw))
	}
	var empty AgentStartMountPreview
	if empty.Count() != 0 || empty.RetainedBytes() != 0 || !empty.ValidFor(protocol.AgentWorkspaceBinding{Mode: "local"}) || empty.ValidFor(b) {
		t.Fatal("empty local list became sandbox evidence")
	}
	for _, bad := range []protocol.AgentWorkspaceBinding{{Mode: "local"}, {Mode: "sbx", Sandbox: b.Sandbox, Path: "/other"}, {Mode: "private", Sandbox: b.Sandbox, Path: b.Path}, {Mode: "sbx", Sandbox: "--private", Path: b.Path}} {
		if p.ValidFor(bad) {
			t.Fatal("wrong mode/primary/name accepted")
		}
	}
	readonly, _ := NewAgentStartMountPreview([]AgentStartMount{{Path: b.Path, ReadOnly: true}})
	if readonly.ValidFor(b) {
		t.Fatal("readonly primary admitted")
	}
}
func TestAgentStartMountPreviewRefusesUnsafeOrUnboundedDisclosure(t *testing.T) {
	for _, path := range []string{"", "relative", "/fixture/../other", "/fixture/", "/private:payload", "/host:/guest", "/private\nvalue", "/private\x00value", "/private\xff", "/" + strings.Repeat("x", 4096)} {
		if p, err := NewAgentStartMountPreview([]AgentStartMount{{Path: path}}); err == nil || p.Count() != 0 || strings.Contains(err.Error(), path) && path != "" {
			t.Fatal("unsafe path admitted or echoed")
		}
	}
	for _, mounts := range [][]AgentStartMount{{{Path: "/same"}, {Path: "/same"}}, {{Path: "/same"}, {Path: "/same", ReadOnly: true}}, make([]AgentStartMount, 4097)} {
		if p, err := NewAgentStartMountPreview(mounts); err == nil || p.Count() != 0 {
			t.Fatal("duplicate/oversized snapshot admitted")
		}
	}
	large := make([]AgentStartMount, 4096)
	for i := range large {
		large[i].Path = fmt.Sprintf("/fixture/%04d/%s", i, strings.Repeat("x", 512))
	}
	if _, err := NewAgentStartMountPreview(large); err == nil {
		t.Fatal("byte budget not bounded")
	}
	for _, mounts := range [][]AgentStartMount{nil, {}, {{Path: "/" + strings.Repeat("x", 4095)}}} {
		if _, err := NewAgentStartMountPreview(mounts); err != nil {
			t.Fatal("valid lexical bound refused", err)
		}
	}
}
