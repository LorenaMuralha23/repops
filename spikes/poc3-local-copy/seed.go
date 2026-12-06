package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Fixture layout pushed by Seed:
//
//	main:      c1 -- c2            (tag v0.1 = c1, lightweight; tag v1.0 = c2, annotated)
//	feature-a: c1 -- c2 -- a1
//	feature-b: c1 -- b1
const fixtureBranches = 3
const fixtureTags = 2

var identity = []string{"-c", "user.name=repops-poc3", "-c", "user.email=repops-poc3@example.invalid",
	"-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false", "-c", "init.defaultBranch=main"}

func (c *Copier) local(ctx context.Context, dir string, args ...string) error {
	_, stderr, err := c.runGit(ctx, dir, false, append(identity, args...)...)
	if err != nil {
		return fmt.Errorf("git %s: %s", args[0], c.cleanStderr(stderr))
	}
	return nil
}

func commitFile(ctx context.Context, c *Copier, dir, file, content, msg string) error {
	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
		return err
	}
	if err := c.local(ctx, dir, "add", "--", file); err != nil {
		return err
	}
	return c.local(ctx, dir, "commit", "--quiet", "-m", msg)
}

// buildFixture creates the fixture repository in a new temp folder.
func (c *Copier) buildFixture(ctx context.Context) (string, error) {
	dir, err := os.MkdirTemp("", "repops-poc3-fixture-")
	if err != nil {
		return "", err
	}
	steps := []func() error{
		func() error { return c.local(ctx, dir, "init", "--quiet", "-b", "main") },
		func() error { return commitFile(ctx, c, dir, "README.md", "# PoC-3 fixture\n", "c1: initial commit") },
		func() error { return c.local(ctx, dir, "tag", "v0.1") },
		func() error { return c.local(ctx, dir, "branch", "feature-b") },
		func() error { return commitFile(ctx, c, dir, "notes.txt", "second\n", "c2: second commit") },
		func() error { return c.local(ctx, dir, "tag", "-a", "v1.0", "-m", "annotated tag v1.0") },
		func() error { return c.local(ctx, dir, "checkout", "--quiet", "-b", "feature-a") },
		func() error { return commitFile(ctx, c, dir, "a.txt", "feature a\n", "a1: feature-a work") },
		func() error { return c.local(ctx, dir, "checkout", "--quiet", "feature-b") },
		func() error { return commitFile(ctx, c, dir, "b.txt", "feature b\n", "b1: feature-b work") },
		func() error { return c.local(ctx, dir, "checkout", "--quiet", "main") },
	}
	for _, s := range steps {
		if err := s(); err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
	}
	return dir, nil
}

// Seed pushes the fixture to remote, which must have no refs (refuses
// otherwise, so it can never overwrite existing history). No force push.
func (c *Copier) Seed(ctx context.Context, remote string) error {
	out, stderr, err := c.runGit(ctx, "", true, "ls-remote", "--", remote)
	if err != nil {
		if isAuthFailure(string(stderr)) {
			return &CopyError{Kind: ErrCredentialRejected, Detail: c.cleanStderr(stderr)}
		}
		return fmt.Errorf("ls-remote before seeding failed: %s", c.cleanStderr(stderr))
	}
	if strings.TrimSpace(string(out)) != "" {
		return fmt.Errorf("refusing to seed: the remote repository already has references")
	}
	dir, err := c.buildFixture(ctx)
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	_, stderr, err = c.runGit(ctx, dir, true, "push", "--quiet", "--", remote,
		"refs/heads/*:refs/heads/*", "refs/tags/*:refs/tags/*")
	if err != nil {
		if isAuthFailure(string(stderr)) {
			return &CopyError{Kind: ErrCredentialRejected, Detail: c.cleanStderr(stderr)}
		}
		return fmt.Errorf("push failed: %s", c.cleanStderr(stderr))
	}
	return nil
}

// Advance adds one commit on top of feature-a and pushes it (fast-forward
// only, no force). Used to show a BR-17 mismatch against an existing copy.
func (c *Copier) Advance(ctx context.Context, remote string) error {
	dir, err := os.MkdirTemp("", "repops-poc3-advance-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	work := filepath.Join(dir, "w")
	_, stderr, err := c.runGit(ctx, dir, true, "clone", "--quiet", "--branch", "feature-a", "--", remote, work)
	if err != nil {
		if isAuthFailure(string(stderr)) {
			return &CopyError{Kind: ErrCredentialRejected, Detail: c.cleanStderr(stderr)}
		}
		return fmt.Errorf("clone for advance failed: %s", c.cleanStderr(stderr))
	}
	if err := commitFile(ctx, c, work, "a2.txt", "advance\n", "a2: new commit after the copy"); err != nil {
		return err
	}
	_, stderr, err = c.runGit(ctx, work, true, "push", "--quiet", "origin", "refs/heads/feature-a:refs/heads/feature-a")
	if err != nil {
		return fmt.Errorf("push failed: %s", c.cleanStderr(stderr))
	}
	return nil
}
