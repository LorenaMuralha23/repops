package exec

import (
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// Reason is why a repository did not succeed, from the closed list of UC-06
// §4.11. Empty means no reason (succeeded). The reason of a repository skipped
// by BR-13 is the text of its plan.SkipReason.
type Reason string

const (
	ReasonChangedSincePreview    Reason = "changed since preview"
	ReasonRevalidationFailed     Reason = "revalidation could not be completed"
	ReasonForbidden              Reason = "remote authorization refused (HTTP 403)"
	ReasonNetwork                Reason = "network error"
	ReasonNotFound               Reason = "repository not found"
	ReasonRefused                Reason = "refused by GitHub"
	ReasonNotApplied             Reason = "change not applied"
	ReasonInternalError          Reason = "internal error"
	ReasonCopyFailed             Reason = "local copy failed"
	ReasonInterrupted            Reason = "interrupted"
	ReasonVerify                 Reason = "verify on GitHub"
	ReasonCredentialRejected     Reason = "credential rejected"         // batch stop
	ReasonRateLimit              Reason = "rate limit reached"          // batch stop
	ReasonAccessRestricted       Reason = "access restricted by GitHub" // batch stop
	ReasonInsufficientPermission Reason = "insufficient permission"     // batch stop
	// Only for repositories not executed: the pre-execution check (UC-06 §4.2)
	// and the output failure (S-14).
	ReasonCredentialNotSaved   Reason = "credential could not be saved"
	ReasonCredentialUnreadable Reason = "credential could not be read"
	ReasonCredentialChanged    Reason = "stored credential changed"
	ReasonOutputFailed         Reason = "output failed"
)

// Phrase is a fixed detail phrase of UC-06 §4.11. Under "verify on GitHub" the
// phrase can also be the text of a batch-stop reason.
type Phrase string

const (
	PhraseForbidden             Phrase = "remote authorization refused (HTTP 403)"
	PhraseForbiddenUndetermined Phrase = "remote authorization refused (HTTP 403); cause could not be determined"
	PhraseNetwork               Phrase = "network error"
	PhraseUnexpected            Phrase = "unexpected response from GitHub"
	PhraseTryAgainLater         Phrase = "try again later"
	PhraseCauseUndetermined     Phrase = "cause could not be determined"
	PhrasePermissionRemoved     Phrase = "a required permission was removed"
	PhraseSSO                   Phrase = "single sign-on authorization required"
	PhraseRepositoryNotFound    Phrase = "remote authorization refused (repository not found or not accessible)"
	PhraseLocal                 Phrase = "local file system error"
	PhraseUnclassified          Phrase = "unclassified git failure"
	PhraseInterrupted           Phrase = "interrupted"
	PhraseVerificationFailed    Phrase = "copy verification failed"
	PhraseInternalError         Phrase = "internal error"
	// RepOps' own pre-checks of a local copy; no text follows them.
	PhrasePathTooLong        Phrase = "local file system error: path too long"
	PhraseInvalidName        Phrase = "local file system error: invalid folder name"
	PhraseTargetNotEmpty     Phrase = "local file system error: target folder is not empty"
	PhraseTempExists         Phrase = "local file system error: incomplete copy folder already exists"
	PhraseOutsideDestination Phrase = "local file system error: path outside the destination folder"
)

// Detail narrows a reason. It is one of: a phrase; a phrase followed by text;
// or GitHub's message alone (S-8). The renderer joins the two, and still
// redacts and sanitizes the text.
type Detail struct {
	Phrase Phrase
	Text   text.SafeText
}

// Retry is the "retry after" field of a rate limit: the reset time, the wait,
// or neither when GitHub gave none. It is only reported (D-020).
type Retry struct {
	At   time.Time
	Wait time.Duration
}

// Entry is the result of one selected repository.
type Entry struct {
	// Repo is the confirmed snapshot; its strings are raw GitHub text.
	Repo    model.RepoSnapshot
	Outcome status.Outcome
	Reason  Reason
	Detail  Detail
	Retry   Retry
	// CopyPath is the verified local copy, whatever happened afterwards.
	CopyPath string
	// IncompleteFolder is a temporary copy folder that remains; it is not a
	// copy. Both paths are raw: redact and sanitize them before display.
	IncompleteFolder string
}

// Stop is what stopped the batch: a BR-18 failure, a pre-execution failure
// (UC-06 §4.2), an output failure or an interrupt. The zero value means that
// nothing did, and the report then shows no notice.
//
// An interrupt is recorded only when it cut something short: a repository was
// not started because of it, or a started one ended "interrupted" (D-058,
// QA-V89). An interrupt that arrived while the last repository finished with
// its real outcome, a success or a failure, is not recorded, and neither is an
// output failure that arrived then: nothing was stopped. The exit status does
// not depend on this field.
type Stop struct {
	Reason Reason
	Retry  Retry
}

// Report is the result of an execution: one entry per selected repository, in
// display order.
type Report struct {
	Entries []Entry
	Stop    Stop
	// InternalError: the execution was refused or crashed. The exit status is
	// then never success.
	InternalError bool
	// Credentials are the credential values of the run, to redact from every
	// text and path before display. They are for nothing else.
	Credentials []ports.Secret
}

// Class is the exit class of the run (UC-06 §5).
func (r Report) Class() status.Class {
	outcomes := make([]status.Outcome, len(r.Entries))
	for i, e := range r.Entries {
		outcomes[i] = e.Outcome
	}
	return status.Classify(outcomes, r.InternalError)
}
