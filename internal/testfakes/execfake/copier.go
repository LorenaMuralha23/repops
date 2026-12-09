package execfake

import (
	"context"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// Method names of the copier, as recorded in CopierStep.Method.
const (
	MethodCopy            = "Copy"
	MethodCheckReferences = "CheckReferences"
)

// CopyReply is one scripted copy.
type CopyReply struct {
	// Announce, if set, is passed to onTempFolder before the result.
	Announce string
	Result   ports.CopyResult
}

// CopierStep is one operation the fake copier "ran".
type CopierStep struct {
	Method string
	Repo   model.RepoSnapshot
	Access ports.Secret
	Path   string // the destination folder (Copy) or the copy path (CheckReferences)
	At     time.Time
}

// Copier is a scripted, in-memory ports.LocalCopier that touches no file. Like
// an adapter, it reports "interrupted" without recording a step when the context
// is already done, and when it is done during the step, then with the announced
// temporary folder left behind. A call with no reply left returns the zero
// (unknown) result. Replies are queued per repository identifier.
type Copier struct {
	Copies map[int64][]CopyReply
	Refs   map[int64][]ports.RefResult

	Steps []CopierStep

	// IgnoreContext models a git run that finishes although the context is
	// done.
	IgnoreContext bool

	// OnCall, if set, runs after a step is recorded and before its reply is
	// taken, as if git were running.
	OnCall func(ctx context.Context, method string, id int64)
}

var _ ports.LocalCopier = (*Copier)(nil)

// Count returns how many steps of method were recorded for the repository.
func (c *Copier) Count(method string, id int64) int {
	n := 0
	for _, s := range c.Steps {
		if s.Method == method && s.Repo.ID == id {
			n++
		}
	}
	return n
}

func (c *Copier) Copy(ctx context.Context, access ports.Secret, r model.RepoSnapshot, folder string,
	onTempFolder func(path string)) ports.CopyResult {
	interrupted := ports.CopyResult{Status: ports.CopyInterrupted}
	if c.done(ctx) {
		return interrupted
	}
	reply, _ := pop(c.Copies, r.ID)
	if reply.Announce != "" {
		onTempFolder(reply.Announce)
	}
	c.run(ctx, CopierStep{Method: MethodCopy, Repo: r, Access: access, Path: folder})
	if c.done(ctx) {
		interrupted.TempFolder = reply.Announce
		return interrupted
	}
	return reply.Result
}

func (c *Copier) CheckReferences(ctx context.Context, access ports.Secret, r model.RepoSnapshot,
	copyPath string) ports.RefResult {
	interrupted := ports.RefResult{Status: ports.RefsInterrupted}
	if c.done(ctx) {
		return interrupted
	}
	c.run(ctx, CopierStep{Method: MethodCheckReferences, Repo: r, Access: access, Path: copyPath})
	if c.done(ctx) {
		return interrupted
	}
	reply, _ := pop(c.Refs, r.ID)
	return reply
}

func (c *Copier) done(ctx context.Context) bool { return ctx.Err() != nil && !c.IgnoreContext }

func (c *Copier) run(ctx context.Context, s CopierStep) {
	s.At = time.Now()
	c.Steps = append(c.Steps, s)
	if c.OnCall != nil {
		c.OnCall(ctx, s.Method, s.Repo.ID)
	}
}
