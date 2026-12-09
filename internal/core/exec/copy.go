package exec

import (
	"errors"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// preCheckPhrases are the details of RepOps' own pre-checks (UC-06 §4.11).
var preCheckPhrases = map[ports.PreCheck]Phrase{
	ports.PreCheckPathTooLong:        PhrasePathTooLong,
	ports.PreCheckInvalidName:        PhraseInvalidName,
	ports.PreCheckTargetNotEmpty:     PhraseTargetNotEmpty,
	ports.PreCheckTempExists:         PhraseTempExists,
	ports.PreCheckOutsideDestination: PhraseOutsideDestination,
}

// copyRepository makes the verified local copy and classifies its result
// (UC-06 §4.5, first match wins). proceed is true only for CopyVerified with a
// copy path (BR-10); otherwise the verdict is final.
//
// The paths are written on the entry as soon as they are known, so that no
// later verdict loses them. A path is reported as a copy only when verified.
func (b *batch) copyRepository(r model.RepoSnapshot, entry *Entry) (v verdict, proceed bool) {
	res := b.cfg.Copier.Copy(b.ctx, b.access, r, b.op.Folder(),
		func(path string) { entry.IncompleteFolder = path })
	// A result the executor cannot trust does not erase the folder announced
	// during the copy: a folder left on disk must not go unreported (QA-V88).
	if res.TempFolder != "" || knownResult(res) {
		entry.IncompleteFolder = res.TempFolder
	}

	copyFailed := func(phrase Phrase, said text.SafeText) (verdict, bool) {
		return failed(ReasonCopyFailed, Detail{Phrase: phrase, Text: said}), false
	}
	switch res.Status {
	case ports.CopyVerified:
		if res.CopyPath != "" {
			entry.CopyPath = res.CopyPath
			return verdict{}, true
		}
	case ports.CopyInterrupted:
		return copyFailed(PhraseInterrupted, text.SafeText{})
	case ports.CopyUnauthorized:
		return cause{reason: ReasonCredentialRejected}.stopped(), false
	case ports.CopyForbidden:
		return b.gitForbidden(r, ReasonCopyFailed, res.Text), false
	case ports.CopyPreCheck:
		if phrase, known := preCheckPhrases[res.PreCheck]; known {
			return copyFailed(phrase, text.SafeText{})
		}
	case ports.CopyNotFound:
		return copyFailed(PhraseRepositoryNotFound, res.Text)
	case ports.CopyLocalError:
		return copyFailed(PhraseLocal, res.Text)
	case ports.CopyNetworkError:
		return copyFailed(PhraseNetwork, res.Text)
	case ports.CopyMismatch:
		return copyFailed(PhraseVerificationFailed, res.Text)
	}
	return copyFailed(PhraseUnclassified, res.Text)
}

// knownResult reports that the copy ended in a way this version knows. A
// "verified" result without a path is not one.
func knownResult(res ports.CopyResult) bool {
	switch res.Status {
	case ports.CopyVerified:
		return res.CopyPath != ""
	case ports.CopyInterrupted, ports.CopyUnauthorized, ports.CopyForbidden, ports.CopyNotFound,
		ports.CopyPreCheck, ports.CopyLocalError, ports.CopyNetworkError, ports.CopyMismatch,
		ports.CopyUnclassified:
		return true
	default:
		return false
	}
}

// checkReferences compares the remote references with the copy (UC-06 §4.4,
// the git rows). proceed is true only for RefsMatch (BR-17).
func (b *batch) checkReferences(r model.RepoSnapshot, copyPath string) (v verdict, proceed bool) {
	res := b.cfg.Copier.CheckReferences(b.ctx, b.access, r, copyPath)

	notCompleted := func(phrase Phrase) (verdict, bool) {
		return failed(ReasonRevalidationFailed, Detail{Phrase: phrase, Text: res.Text}), false
	}
	switch res.Status {
	case ports.RefsMatch:
		return verdict{}, true
	case ports.RefsDiffer:
		return failed(ReasonChangedSincePreview, Detail{}), false
	case ports.RefsInterrupted:
		// No copy running and no change request sent (D-054 OQ-4).
		return failed(ReasonInterrupted, Detail{}), false
	case ports.RefsUnauthorized:
		return cause{reason: ReasonCredentialRejected}.stopped(), false
	case ports.RefsForbidden:
		return b.gitForbidden(r, ReasonRevalidationFailed, res.Text), false
	case ports.RefsNotFound:
		return notCompleted(PhraseRepositoryNotFound)
	case ports.RefsLocalError:
		return notCompleted(PhraseLocal)
	case ports.RefsNetworkError:
		return notCompleted(PhraseNetwork)
	default:
		return notCompleted(PhraseUnclassified)
	}
}

// gitForbidden classifies a git 403 with read-only probes (ADR-0006 item 7c):
// GET /user, then, only if the credential works, the repository read. reason is
// that of the step that got the 403. Nothing here lets the repository proceed.
// An interrupt that aborts either probe gives "interrupted" (plan A-3).
func (b *batch) gitForbidden(r model.RepoSnapshot, reason Reason, said text.SafeText) verdict {
	undetermined := failed(reason, Detail{Phrase: PhraseForbiddenUndetermined, Text: said})

	switch c, reach := b.probe(b.ctx); reach {
	case 0:
		return interrupted()
	case auth.ReachGlobal:
		return c.stopped()
	case auth.ReachRepository:
	default:
		return undetermined
	}

	changed := failed(ReasonChangedSincePreview, Detail{})
	state, err := b.cfg.Operation.Read(b.ctx, b.access, r)
	if err != nil {
		err = normalize(err)
		if c, ok := directStop(err); ok {
			return c.stopped()
		}
		if b.aborted(err) {
			return interrupted()
		}
		var unexpected *ports.UnexpectedError
		if errors.As(err, &unexpected) && (unexpected.Redirect() || unexpected.Status == 404) {
			return changed
		}
		return undetermined
	}
	switch b.compare(r, state).result {
	case stateMatches:
		return failed(reason, Detail{Phrase: PhraseForbidden, Text: said})
	case stateIncomplete:
		return undetermined
	default:
		return changed
	}
}
