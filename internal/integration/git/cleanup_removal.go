package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"radar/internal/agentservice"
	"radar/internal/integration"
	"radar/internal/integration/workspace"
	workspacegroup "radar/internal/integration/workspace/group"
)

// The caller captures this filesystem binding under the original note
// transaction and retains deletion admission through identity validation, proofs
// and native removal. Capture alone grants no authority to remove a checkout.
// This coordinates cooperating Radar writers, not external Git or filesystem
// mutation; an in-flight command can have effects before a post-check refuses.
type cleanupRemoval struct {
	root          string
	owner         workspacegroup.Workspace
	member        workspacegroup.Member
	gitDir        string
	validation    *workspace.MemberCleanupValidation
	files         map[string]os.FileInfo
	gitFiles      map[string]os.FileInfo
	pointers      map[string][]byte
	publishedHead string
	removed       bool
}

func newCleanupRemoval(root string, owner workspacegroup.Workspace, member workspacegroup.Member, validation *workspace.MemberCleanupValidation, publication *cleanupPublication) (*cleanupRemoval, error) {
	p := &cleanupRemoval{root: root, owner: owner, member: member, validation: validation,
		files: map[string]os.FileInfo{}, gitFiles: map[string]os.FileInfo{}, pointers: map[string][]byte{}}
	if publication != nil {
		p.publishedHead = publication.head
	}
	for _, path := range []string{root, owner.Path, member.Path, member.Repository} {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		p.files[path] = info
	}
	for _, path := range []string{filepath.Join(member.Path, ".git"), filepath.Join(member.Repository, ".git")} {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) && path == filepath.Join(member.Repository, ".git") {
			// A native bare repository has no checkout-style pointer. Pin
			// that absence; actual Git validation must still establish the
			// repository identity before this binding can authorize effects.
			p.gitFiles[path] = nil
			continue
		}
		if err != nil {
			return nil, err
		}
		p.gitFiles[path] = info
		if info.Mode().IsRegular() {
			data, err := readCleanupGitPointer(path)
			if err != nil {
				return nil, err
			}
			p.pointers[path] = data
		}
	}
	if err := p.pinGitAdministration(); err != nil {
		return nil, err
	}
	return p, nil
}

// Linked worktree administration is small filesystem metadata. Pin it before
// native identity reads so branch switches, repointed common dirs/backlinks,
// replaced registrations and newly locked worktrees cannot outlive that proof.
func (p *cleanupRemoval) pinGitAdministration() error {
	pointer, ok := p.pointers[filepath.Join(p.member.Path, ".git")]
	if !ok {
		return fmt.Errorf("managed member must have a linked Git pointer")
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(pointer)), "gitdir:")
	target = strings.TrimSpace(target)
	if !ok || target == "" {
		return fmt.Errorf("managed Git pointer is invalid")
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(p.member.Path, target)
	}
	p.gitDir = filepath.Clean(target)
	info, err := os.Stat(p.gitDir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("managed Git administration is not a directory")
	}
	p.files[p.gitDir] = info
	for _, name := range []string{"HEAD", "commondir", "gitdir"} {
		path := filepath.Join(p.gitDir, name)
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("managed Git administration must use regular files: %s", path)
		}
		data, err := readCleanupGitPointer(path)
		if err != nil {
			return err
		}
		p.gitFiles[path], p.pointers[path] = info, data
	}
	return p.validateGitUnlocked()
}

func (p *cleanupRemoval) validateGitUnlocked() error {
	if p.removed {
		return nil
	}
	if _, err := os.Lstat(filepath.Join(p.gitDir, "locked")); !os.IsNotExist(err) {
		if err != nil {
			return err
		}
		return fmt.Errorf("managed worktree is locked: %s", p.member.Path)
	}
	return nil
}

func readCleanupGitPointer(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil {
		return nil, err
	}
	if len(data) > 4096 {
		return nil, fmt.Errorf("managed Git pointer is too large; inspect before retrying")
	}
	return data, nil
}

// No registry load here: final publication also invokes this inside Update's
// mutex so compare-and-remove cannot use a stale registry or deadlock on Load.
func (p *cleanupRemoval) validate(ctx context.Context, registry workspacegroup.Registry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := workspace.DefaultRoot()
	if err != nil {
		return err
	}
	if filepath.Clean(root) != filepath.Clean(p.root) {
		return fmt.Errorf("configured workspace root changed; preview cleanup again")
	}
	owner, found := workspacegroup.FindByID(registry, p.owner.ID)
	if !found || !reflect.DeepEqual(owner, p.owner) {
		return fmt.Errorf("managed worktree registration changed; inspect before retrying")
	}
	if err := agentservice.CheckWorkspaceRemoval(owner.Path); err != nil {
		return err
	}
	if err := p.validateGitUnlocked(); err != nil {
		return err
	}
	for path, expected := range p.files {
		if p.removed && path == p.gitDir {
			continue
		}
		if p.removed && path == p.member.Path {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				return fmt.Errorf("managed worktree path remains or was replaced after removal; inspect before retrying")
			}
			continue
		}
		actual, err := os.Stat(path)
		if path == p.owner.Path || path == p.member.Path {
			actual, err = os.Lstat(path)
		}
		if err != nil {
			return err
		}
		if !actual.IsDir() || !os.SameFile(expected, actual) {
			return fmt.Errorf("managed worktree filesystem identity changed; inspect before retrying")
		}
	}
	for path, expected := range p.gitFiles {
		if p.removed && (path == filepath.Join(p.member.Path, ".git") || filepath.Dir(path) == p.gitDir) {
			continue
		}
		actual, err := os.Lstat(path)
		if expected == nil {
			if !os.IsNotExist(err) {
				return fmt.Errorf("managed Git layout changed; inspect before retrying")
			}
			continue
		}
		if err != nil {
			return err
		}
		if actual.Mode().Type() != expected.Mode().Type() || !os.SameFile(expected, actual) {
			return fmt.Errorf("managed Git filesystem identity changed; inspect before retrying")
		}
		if before, ok := p.pointers[path]; ok {
			after, err := readCleanupGitPointer(path)
			if err != nil {
				return err
			}
			if !bytes.Equal(before, after) {
				return fmt.Errorf("managed Git pointer changed; inspect before retrying")
			}
		}
	}
	if !p.removed {
		if err := validateCleanupMemberPaths(p.root, p.member); err != nil {
			return err
		}
	}
	if p.validation != nil && p.removed {
		return p.validation.ValidateAfterRemoval(ctx, registry)
	}
	return ctx.Err()
}

func (p *cleanupRemoval) refresh(ctx context.Context) error {
	return workspacegroup.WithNoteLock(p.root, func() error {
		registry, err := workspacegroup.Load(p.root)
		if err != nil {
			return err
		}
		if err := p.validate(ctx, registry); err != nil {
			return err
		}
		if p.validation != nil && !p.removed {
			return p.validation.Validate(ctx)
		}
		return ctx.Err()
	})
}

type cleanupRemovalRunner struct {
	workspace.Runner
	binding *cleanupRemoval
}

func (r cleanupRemovalRunner) Run(ctx context.Context, cwd, name string, args ...string) (string, error) {
	if err := r.binding.refresh(ctx); err != nil {
		return "", err
	}
	output, err := r.Runner.Run(ctx, cwd, name, args...)
	// This read occurs under the native branch lease before removal. A safe
	// proof may not silently authorize a newer head after the note callback.
	if err == nil && r.binding.publishedHead != "" && name == "git" && cwd == r.binding.member.Repository && slices.Equal(args, []string{"rev-parse", "--verify", "refs/heads/" + r.binding.member.Branch}) && strings.TrimSpace(output) != r.binding.publishedHead {
		err = fmt.Errorf("managed branch changed after publication verification; preview cleanup again")
	}
	if err == nil && name == "git" && len(args) >= 5 && args[0] == "-C" && args[1] == r.binding.member.Path && args[2] == "worktree" && args[3] == "remove" {
		r.binding.removed = true
	}
	return output, errors.Join(err, r.binding.refresh(ctx))
}

func (p *cleanupRemoval) execute(ctx context.Context, mode integration.CleanupMode, allowBranchDeletion bool) error {
	runner := cleanupRemovalRunner{Runner: workspace.ExecRunner{}, binding: p}
	if _, err := workspace.RemoveManagedWorktree(ctx, runner, p.member, mode, allowBranchDeletion); err != nil {
		return err
	}
	// Native path/registration/branch absence was independently observed under
	// the existing repository+branch writer lease. Publish only the expected
	// owner's member change, preserving every unrelated concurrent update.
	return workspacegroup.WithNoteLock(p.root, func() error {
		return workspacegroup.Update(p.root, func(registry *workspacegroup.Registry) error {
			if err := p.validate(ctx, *registry); err != nil {
				return err
			}
			for i := range registry.Workspaces {
				if registry.Workspaces[i].ID == p.owner.ID {
					registry.Workspaces[i].Members = slices.DeleteFunc(registry.Workspaces[i].Members, func(member workspacegroup.Member) bool {
						return member.Path == p.member.Path
					})
					break
				}
			}
			return nil
		})
	})
}
