package integration

import "os"

// AgentStartRegistryEvidence is an opaque, transient pair of metadata snapshots
// from a provider's bounded read of its original planned final record. It is not
// execution authority, write attribution or actual declared-resource outcomes.
// Zero means unknown. No selectors, record data, callbacks or errors are retained;
// JSON is deliberately {}. Only the provider knows its native registry schema.
type AgentStartRegistryEvidence struct{ root, file os.FileInfo }

// NewAgentStartRegistryEvidence accepts already-observed metadata, performs no
// I/O and grants no admission. The provider must first validate original binding,
// bounded record equality and its own read continuity under the caller deadline.
func NewAgentStartRegistryEvidence(root, file os.FileInfo) AgentStartRegistryEvidence {
	if root == nil || file == nil || !root.IsDir() || !file.Mode().IsRegular() || file.Size() < 0 || file.Size() > 1<<20 {
		return AgentStartRegistryEvidence{}
	}
	return AgentStartRegistryEvidence{root: root, file: file}
}

// Same checks two independently acquired snapshots without re-reading anything.
// Unknown never matches, including another unknown. Directory content writes are
// allowed; root/file identity and modes and file size/mtime must remain stable.
// This cannot detect changes restored between reads or promise future stability.
func (a AgentStartRegistryEvidence) Same(b AgentStartRegistryEvidence) bool {
	return a.root != nil && b.root != nil && a.file != nil && b.file != nil &&
		os.SameFile(a.root, b.root) && a.root.Mode() == b.root.Mode() &&
		os.SameFile(a.file, b.file) && a.file.Mode() == b.file.Mode() &&
		a.file.Size() == b.file.Size() && a.file.ModTime().Equal(b.file.ModTime())
}
