package copier

import (
	"context"
	"os"
	"path/filepath"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// failKind is how one git step ended, before it is mapped to a CopyStatus or a
// RefStatus. The zero value is not a kind.
type failKind int

const (
	fkInterrupted failKind = iota + 1
	fkUnauthorized
	fkForbidden
	fkNotFound
	fkLocal
	fkNetwork
	fkUnclassified
	fkMismatch // the lists differ (verification) or the copy changed (reference check)
)

// failure is a step that did not succeed, with the redacted and sanitized text.
type failure struct {
	kind failKind
	text text.SafeText
}

func fail(k failKind, msg string, secrets []string) *failure {
	return &failure{kind: k, text: text.Sanitize(text.Redact(msg, secrets))}
}

func (c *Copier) fire(point, path string) {
	if c.hook != nil {
		c.hook(point, path)
	}
}

func (c *Copier) gitPath() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.git
}

// judge decides whether one finished git process succeeded and, if not, how it
// failed (plan §5.7, §5.8, §5.4). The rule order is the plan's: the parent
// context done wins over everything, whatever ended the process; then a
// launch failure; then RepOps' own timeout, with the class of its command; then
// the exit code through the classifier; then a reference list over the cap,
// which is a failure and never a truncation. Every non-success is a failure
// that the callers map to a result that is never "verified".
func (c *Copier) judge(res runResult, cmd gitCommand, paths, secrets []string) *failure {
	switch {
	case res.ctxDone:
		return &failure{kind: fkInterrupted}
	case res.launchErr != nil:
		return fail(fkUnclassified, "git could not be run: "+res.launchErr.Error(), secrets)
	case res.timedOut:
		if cmd.timeoutClass() == classNetwork {
			return fail(fkNetwork, "timed out", secrets)
		}
		return fail(fkUnclassified, "timed out", secrets)
	case res.exitCode != 0:
		cl := classify(res.stderr, paths, c.goos, secrets)
		kinds := map[failClass]failKind{classUnclassified: fkUnclassified, classUnauthorized: fkUnauthorized,
			classForbidden: fkForbidden, classNotFound: fkNotFound, classLocal: fkLocal, classNetwork: fkNetwork}
		k, ok := kinds[cl.class]
		if !ok {
			k = fkUnclassified
		}
		return &failure{kind: k, text: cl.detail}
	case res.stdoutOver && (cmd == cmdLsRemote || cmd == cmdForEachRef):
		return fail(fkUnclassified, "reference list too large", secrets)
	}
	return nil
}

// copyStatuses and refStatuses map a failure kind to the port's values.
var copyStatuses = map[failKind]ports.CopyStatus{
	fkInterrupted: ports.CopyInterrupted, fkUnauthorized: ports.CopyUnauthorized, fkForbidden: ports.CopyForbidden,
	fkNotFound: ports.CopyNotFound, fkLocal: ports.CopyLocalError, fkNetwork: ports.CopyNetworkError,
	fkUnclassified: ports.CopyUnclassified, fkMismatch: ports.CopyMismatch,
}

var refStatuses = map[failKind]ports.RefStatus{
	fkInterrupted: ports.RefsInterrupted, fkUnauthorized: ports.RefsUnauthorized, fkForbidden: ports.RefsForbidden,
	fkNotFound: ports.RefsNotFound, fkLocal: ports.RefsLocalError, fkNetwork: ports.RefsNetworkError,
	fkUnclassified: ports.RefsUnclassified, fkMismatch: ports.RefsDiffer,
}

// copyFailure is the result of a failed copy after step 4: the status of the
// failure, and the temporary folder when it still exists (QA-V88 residual).
func copyFailure(f *failure, temp string) ports.CopyResult {
	st, ok := copyStatuses[f.kind]
	if !ok {
		st = ports.CopyUnclassified
	}
	return withTemp(ports.CopyResult{Status: st, Text: f.text}, temp)
}

// withTemp reports temp as the temporary folder when it exists. It is the only
// place a result gets a TempFolder after step 4.
func withTemp(res ports.CopyResult, temp string) ports.CopyResult {
	if temp != "" {
		if _, err := os.Lstat(temp); err == nil {
			res.TempFolder = temp
		}
	}
	return res
}

func interruptedCopy(temp string) ports.CopyResult {
	return withTemp(ports.CopyResult{Status: ports.CopyInterrupted}, temp)
}

// Copy makes one verified local copy (plan §5.5, ADR-0006 items 2, 4, 6).
//
// Steps 1 to 3 (pre-checks) start no git process and create nothing but the
// last level of the destination. Step 4 announces and creates the temporary
// folder; step 5 clones into it; step 6 verifies the clone against the remote
// by complete, strictly parsed reference lists; step 7, the last failable one,
// renames the temporary folder to its final name without ever replacing
// anything. A verified result is returned right after the rename.
func (c *Copier) Copy(ctx context.Context, access ports.Secret, r model.RepoSnapshot, folder string,
	onTempFolder func(path string)) ports.CopyResult {
	if ctx.Err() != nil {
		return ports.CopyResult{Status: ports.CopyInterrupted}
	}
	p, res, ok := c.preChecks(folder, r, onTempFolder)
	if !ok {
		return res
	}
	if ctx.Err() != nil {
		return ports.CopyResult{Status: ports.CopyInterrupted}
	}
	if err := c.CheckGit(ctx); err != nil {
		if ctx.Err() != nil {
			return ports.CopyResult{Status: ports.CopyInterrupted}
		}
		return ports.CopyResult{Status: ports.CopyUnclassified, Text: text.Sanitize("git could not be run")}
	}
	if ctx.Err() != nil {
		return ports.CopyResult{Status: ports.CopyInterrupted}
	}
	token := access.Reveal()
	secrets := []string{token}

	// Step 4: announce, then create the temporary folder (exclusive: Mkdir
	// fails on any existing entry, a link created in the meantime included).
	if onTempFolder != nil {
		onTempFolder(p.temp)
	}
	if err := os.Mkdir(p.temp, 0o777); err != nil {
		// Nothing was created by this call, so no folder is reported (A-9).
		return localError("temporary folder: " + err.Error())
	}

	// Step 5: the bare clone. The URL is built only from the confirmed snapshot.
	clone := c.run(ctx, runSpec{git: c.gitPath(), network: true, token: token,
		args:      []string{"clone", "--bare", "--quiet", "--", c.repoURL(r), p.temp},
		timeout:   cmdClone.timeout(),
		stdoutCap: smallStdoutCap})
	if f := c.judge(clone, cmdClone, []string{p.temp, p.dest}, secrets); f != nil {
		return copyFailure(f, p.temp)
	}

	// Step 6: verify, fail closed.
	c.fire("before-verify", p.temp)
	cmp := c.compareRefs(ctx, token, r, p.temp, []string{p.temp, p.dest})
	switch {
	case cmp.fail != nil:
		return copyFailure(cmp.fail, p.temp)
	case !cmp.equal:
		return copyFailure(&failure{kind: fkMismatch, text: cmp.diff}, p.temp)
	}

	c.fire("after-verify", p.temp)

	// Step 7: the last failable step.
	return c.finishRename(ctx, p, secrets)
}

// finishRename is step 7 (plan §5.5, QA-P5-1). It never replaces anything:
// the target is looked at once more, because the clone may have taken minutes,
// and then moved to with a no-replace rename. The only removal in the
// destination is the directory-only removal of an empty target.
func (c *Copier) finishRename(ctx context.Context, p copyPaths, secrets []string) ports.CopyResult {
	if ctx.Err() != nil {
		return interruptedCopy(p.temp)
	}
	changed := func() ports.CopyResult {
		return withTemp(localError("target changed during the copy"), p.temp)
	}
	kind, err := kindOf(p.target)
	if err != nil || (kind != entryMissing && kind != entryDir) {
		return changed()
	}
	if kind == entryDir {
		empty, err := dirIsEmpty(p.target)
		if err != nil || !empty {
			return changed()
		}
		c.fire("before-remove", p.target)
		if err := removeEmptyDir(p.target); err != nil {
			return withTemp(ports.CopyResult{Status: ports.CopyLocalError,
				Text: text.Sanitize(text.Redact("target folder could not be removed: "+err.Error(), secrets))}, p.temp)
		}
	}
	c.fire("before-rename", p.target)
	if err := renameNoReplace(p.temp, p.target); err != nil {
		msg := "the copy could not be moved to its final name: " + err.Error()
		if _, serr := os.Lstat(p.target); serr == nil {
			msg = "target changed during the copy"
		}
		return withTemp(ports.CopyResult{Status: ports.CopyLocalError,
			Text: text.Sanitize(text.Redact(msg, secrets))}, p.temp)
	}
	// Nothing after the rename can fail: no context check, no file system call
	// (QA-S5-16, AC-22, SQ-8). The hook is a test seam, nil in production.
	c.fire("after-rename", p.target)
	return ports.CopyResult{Status: ports.CopyVerified, CopyPath: p.target}
}

// CheckReferences compares the remote branch and tag references with the
// verified copy (plan §5.6, ADR-0006 item 5, BR-17). It never writes to the
// copy.
func (c *Copier) CheckReferences(ctx context.Context, access ports.Secret, r model.RepoSnapshot,
	copyPath string) ports.RefResult {
	if ctx.Err() != nil {
		return ports.RefResult{Status: ports.RefsInterrupted}
	}
	refLocal := func(msg string) ports.RefResult {
		return ports.RefResult{Status: ports.RefsLocalError, Text: text.Sanitize(msg)}
	}
	// Defense in depth: the path must be the copy of this repository, a plain
	// folder, never a link.
	if nameProblem(r.Owner, r.Name, c.goos) {
		return refLocal("invalid folder name")
	}
	if !filepath.IsAbs(copyPath) || filepath.Clean(copyPath) != copyPath || filepath.Base(copyPath) != r.Name {
		return refLocal("the copy path is not the copy of this repository")
	}
	if kind, err := kindOf(copyPath); err != nil || kind != entryDir {
		return refLocal("the copy is not a folder")
	}
	if err := c.CheckGit(ctx); err != nil {
		if ctx.Err() != nil {
			return ports.RefResult{Status: ports.RefsInterrupted}
		}
		return ports.RefResult{Status: ports.RefsUnclassified, Text: text.Sanitize("git could not be run")}
	}
	token := access.Reveal()
	cmp := c.compareRefs(ctx, token, r, copyPath, []string{copyPath, filepath.Dir(copyPath)})
	switch {
	case cmp.fail != nil:
		st, ok := refStatuses[cmp.fail.kind]
		if !ok {
			st = ports.RefsUnclassified
		}
		return ports.RefResult{Status: st, Text: cmp.fail.text}
	case !cmp.equal:
		return ports.RefResult{Status: ports.RefsDiffer, Text: cmp.diff}
	}
	return ports.RefResult{Status: ports.RefsMatch}
}

// refCompare is the result of comparing the remote with a copy: equal, or
// different (diff), or not comparable (fail).
type refCompare struct {
	equal bool
	diff  text.SafeText
	fail  *failure
}

// repoURL is the clone URL, built only from the confirmed snapshot's owner and
// name (Options.ScopeBase is "https://github.com/" in production).
func (c *Copier) repoURL(r model.RepoSnapshot) string {
	return c.opts.ScopeBase + r.Owner + "/" + r.Name + ".git"
}

// compareRefs runs "ls-remote --heads --tags" against the remote and
// "for-each-ref refs/heads refs/tags" on the copy at gitDir, requires both to
// exit 0 with the context not done, reads both outputs completely, parses them
// with the strict grammar and compares name to object ID in both directions
// (plan §5.5 step 6, §5.6). Anything that is not a clean comparison is a
// failure, never a match.
func (c *Copier) compareRefs(ctx context.Context, token string, r model.RepoSnapshot, gitDir string,
	paths []string) refCompare {
	secrets := []string{token}
	unexpected := refCompare{fail: fail(fkUnclassified, errRefList.Error(), secrets)}

	remoteRes := c.run(ctx, runSpec{git: c.gitPath(), network: true, token: token,
		args:      []string{"ls-remote", "--heads", "--tags", "--", c.repoURL(r)},
		timeout:   c.lsTimeout,
		stdoutCap: c.refCap})
	if f := c.judge(remoteRes, cmdLsRemote, nil, secrets); f != nil {
		return refCompare{fail: f}
	}
	remote, err := parseRefList(remoteRes.stdout, '\t', true)
	if err != nil {
		return unexpected
	}

	localRes := c.run(ctx, runSpec{git: c.gitPath(),
		args: []string{"--git-dir=" + gitDir, "for-each-ref", "--format=%(objectname) %(refname)",
			"refs/heads", "refs/tags"},
		timeout:   c.feTimeout,
		stdoutCap: c.refCap})
	if f := c.judge(localRes, cmdForEachRef, paths, secrets); f != nil {
		return refCompare{fail: f}
	}
	local, err := parseRefList(localRes.stdout, ' ', false)
	if err != nil || !sameHashLength(remote, local) {
		return unexpected
	}
	diff, equal := diffRefs(remote, local, secrets)
	return refCompare{equal: equal, diff: diff}
}
