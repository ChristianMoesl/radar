package agentservice

import (
	"context"
	"crypto/sha256"
	"path/filepath"
)

// Retained startup binds the original runner configuration, not just the
// registration pointing at it. Reuse bounded no-follow/nonblocking native reads;
// retain only leaf identity and a hash, never private contents or parsed policy.
// This does not attest what a child later loads or change ordinary loaders.
func captureStartConfig(ctx context.Context, id string) (stopFile, error) {
	if removalContextError(ctx) != nil {
		return stopFile{}, startPlanUnavailable()
	}
	dir, err := instanceDir(id)
	if err != nil {
		return stopFile{}, startPlanUnavailable()
	}
	data, info, err := diagnosticCheckpoint(filepath.Join(dir, "config.json"))
	if err != nil || removalContextError(ctx) != nil {
		return stopFile{}, startPlanUnavailable()
	}
	return stopFile{info: info, hash: sha256.Sum256(data)}, nil
}

func (c *startCapture) configCurrent(ctx context.Context) bool {
	config, err := captureStartConfig(ctx, c.reg.ID)
	return err == nil && sameStopLeaf(c.config, config)
}
