package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// The prompts of "repops delete" before the preview (UC-05 spec §4.4, plan
// §3.4 to §3.7): the copy choice, the destination folder (parsing and
// validation), the refusal of names that cannot be copied and the git check.
// Functions only: the command that calls them arrives with the wiring slice.
// Dialogue text goes to standard output; cancel and error messages to standard
// error.

// deleteName is the command name in messages.
const deleteName = "delete"

const (
	// promptCopyChoice is the copy choice prompt (spec §4.4 [S-4], D-8 (b)).
	promptCopyChoice = "Keep a local copy before deleting? Type copy to keep a local copy, " +
		"or nocopy to delete without a copy: "
	// msgCopyChoiceInvalid is the re-ask message; it is part of the dialogue and
	// goes to standard output (UC-04 SI-3 rule).
	msgCopyChoiceInvalid = "type copy or nocopy"
	// promptFolder is the folder prompt (spec §4.4).
	promptFolder = "Destination folder for the local copies: "

	// msgDeleteCancelled goes to standard error with the command prefix.
	msgDeleteCancelled = "cancelled; no repository or folder was changed"
	// msgDeleteTerminalFail is a prompt read or write failure, or a preview
	// write failure (exit 1); msgSelectTerminalTodo is its next step.
	msgDeleteTerminalFail = "the terminal could not be read or written; no repository or folder was changed."
)

// deleteDialog is the text of the shared endings for this command (dialog.go).
var deleteDialog = dialog{name: deleteName, cancelMsg: msgDeleteCancelled, terminalFailMsg: msgDeleteTerminalFail}

// Details of the folder messages: the failed check, in fixed English. The text
// of an operating system error is never shown (QA-S5-8).
const (
	folderDetailEmpty      = "the path is empty"
	folderDetailText       = "the path contains a control or format character, or text that is not valid"
	folderDetailDevice     = `the path is a device path (\\.\ or \\?\)`
	folderDetailColon      = "the path has a colon other than after the drive letter (alternate data stream)"
	folderDetailTrailing   = "the path has a segment that ends with a dot or a space"
	folderDetailReserved   = "the path has a segment that is a reserved device name (such as CON, NUL, COM1 or LPT1)"
	folderDetailCwd        = "the current folder could not be determined to resolve the relative path"
	folderDetailNotAbs     = "the path could not be resolved to an absolute path"
	folderDetailNotFolder  = "it is not a folder"
	folderDetailNoParent   = "it does not exist and its parent folder does not exist: create the parent folder first"
	folderDetailCannotLook = "it could not be checked"
	folderDetailNotWrite   = "it cannot be written to"
	// folderDetailTooLong is built with the longest name (sanitized when shown).
	folderDetailTooLong = "the path is too long for a copy of %s on Windows (limit %d bytes)"
	// folderDetailProbeLeft names the leftover of the writability check (SQ-7).
	folderDetailProbeLeft = "the check could not be cleaned up: remove %s yourself"

	// incompleteSuffix is the temporary-folder suffix of a copy (ADR-0006 item 6).
	incompleteSuffix = ".repops-incomplete"
	// probePrefix starts the name of the writability check; the rest is random,
	// so a leftover is recognizable (spec §10).
	probePrefix = ".repops-probe-"
)

// folderError is an unusable destination folder: shown is the folder as the
// user will recognise it (raw, shown only after redaction and sanitizing) and
// detail the failed check.
type folderError struct {
	shown, detail string
}

func (e *folderError) Error() string { return e.detail }

// --- the copy choice (spec §4.4 [S-4], plan §3.4) ----------------------------

// copyChoice is the typed choice. The zero value is "none": it never reaches
// the preview and never means "delete completely" (UC-06 §4.1).
type copyChoice int

const (
	choiceNone copyChoice = iota
	choiceCopy
	choiceNoCopy
)

// parseCopyChoice reads a typed choice: copy or nocopy, ASCII case-insensitive,
// surrounding white space (strings.TrimSpace) and the line ending ignored.
// empty is true when nothing is left after that.
func parseCopyChoice(line string) (choice copyChoice, empty bool) {
	switch asciiLower(strings.TrimSpace(line)) {
	case "":
		return choiceNone, true
	case "copy":
		return choiceCopy, false
	case "nocopy":
		return choiceNoCopy, false
	}
	return choiceNone, false
}

// askCopyChoice is the copy choice prompt. Any other non-empty input, and a line
// that is too long, shows msgCopyChoiceInvalid on standard output and asks again
// (a discard before each prompt); the selection is the caller's and is kept.
// Empty input, end of input and a signal cancel (exit 4); a read or write
// failure is exit 1. ok is true only with a choice; otherwise code is the exit
// status and the message is already printed.
func askCopyChoice(ctx context.Context, p *prompter, stderr io.Writer) (choice copyChoice, code int, ok bool) {
	for {
		line, kind := p.ask(ctx, promptCopyChoice)
		switch kind {
		case answered:
			// A signal that arrived with the answer is a cancel (OQ-1).
			if ctx.Err() != nil {
				return choiceNone, deleteDialog.cancelled(p, stderr), false
			}
			c, empty := parseCopyChoice(line)
			if empty {
				return choiceNone, deleteDialog.cancelled(p, stderr), false
			}
			if c != choiceNone {
				return c, ExitSuccess, true
			}
		case tooLong:
			// Invalid input like any other, shown below.
		case endOfInput, interrupted:
			return choiceNone, deleteDialog.cancelled(p, stderr), false
		default: // failed
			return choiceNone, deleteDialog.terminalFailed(p, stderr), false
		}
		if _, err := io.WriteString(p.out, msgCopyChoiceInvalid+"\n"); err != nil {
			return choiceNone, deleteDialog.terminalFailed(p, stderr), false
		}
	}
}

// --- names that cannot be copied (spec §4.4 [S-5], AC-37) --------------------

// hasIncompleteSuffix reports whether name ends with ".repops-incomplete",
// compared ASCII case-insensitively (the copier's rule).
func hasIncompleteSuffix(name string) bool {
	if len(name) < len(incompleteSuffix) {
		return false
	}
	return asciiLower(name[len(name)-len(incompleteSuffix):]) == incompleteSuffix
}

// refuseIncompleteSuffix is the refusal of AC-37. With a copy, any selected
// repository whose name ends with ".repops-incomplete" ends the command before
// the preview: one line per such repository, exit 1, nothing created. It returns
// true when it refused (the lines are printed and code is the exit status).
func refuseIncompleteSuffix(p *prompter, items []model.RepoSnapshot, secrets []string, stderr io.Writer) (code int, refused bool) {
	var lines []string
	for _, r := range items {
		if hasIncompleteSuffix(r.Name) {
			lines = append(lines, fmt.Sprintf(msgIncompleteSuffix, safeName(r.Owner+"/"+r.Name, secrets), incompleteSuffix))
		}
	}
	if len(lines) == 0 {
		return ExitSuccess, false
	}
	discard(p.t)
	printFailure(stderr, deleteName, lines)
	return ExitFailure, true
}

// msgIncompleteSuffix is one line per refused repository: %s the sanitized
// owner/name, %s the suffix.
const msgIncompleteSuffix = "%s cannot be copied: its name ends with %s, which RepOps uses for unfinished copies. " +
	"Deselect it, or choose nocopy to delete it without a copy. Nothing was copied, deleted or created."

// --- the folder prompt (spec §4.4, plan §3.5) --------------------------------

// askFolderLine is the folder prompt. An empty line, end of input, a line over
// the cap and a signal cancel (exit 4, no re-ask); a read or write failure is
// exit 1. The line is returned as typed.
func askFolderLine(ctx context.Context, p *prompter, stderr io.Writer) (line string, code int, ok bool) {
	line, kind := p.ask(ctx, promptFolder)
	switch kind {
	case answered:
	case failed:
		return "", deleteDialog.terminalFailed(p, stderr), false
	default: // tooLong, endOfInput, interrupted
		return "", deleteDialog.cancelled(p, stderr), false
	}
	if ctx.Err() != nil || strings.TrimSpace(line) == "" {
		return "", deleteDialog.cancelled(p, stderr), false
	}
	return line, ExitSuccess, true
}

// folderEnv is what the folder rules depend on. The zero value, with goos set,
// is production; tests set the other fields.
type folderEnv struct {
	// goos selects the Windows rules (Deps.GOOS); they apply when it is "windows".
	goos string
	// cwd is the folder a relative path is resolved against; empty means
	// os.Getwd.
	cwd string
	// join builds the temporary path for the length check: the path-joining
	// function of the target system (filepath.Join in production), the same
	// expression the copier uses, so the Windows rule is testable on every OS
	// (AC-08).
	join func(elem ...string) string
	// removeFile and removeDir remove the check file or the check folder; nil
	// means the file-only and directory-only calls.
	removeFile, removeDir func(path string) error
}

func (e folderEnv) joinPath(elem ...string) string {
	if e.join != nil {
		return e.join(elem...)
	}
	return filepath.Join(elem...)
}

func (e folderEnv) rmFile(path string) error {
	if e.removeFile != nil {
		return e.removeFile(path)
	}
	return removeFileOnly(path)
}

func (e folderEnv) rmDir(path string) error {
	if e.removeDir != nil {
		return e.removeDir(path)
	}
	return removeDirOnly(path)
}

// parseFolder turns the typed line into the absolute, cleaned folder. It is pure
// except for resolving a drive-relative or root-relative path, which the system
// does (plan §3.5 rule 4, A-8). It creates and reads nothing. Steps: remove the
// white space and one surrounding pair of ASCII double quotes and nothing else;
// refuse control and format characters; on Windows refuse the forms of P-2;
// resolve and clean.
func parseFolder(line, goos, cwd string) (string, error) {
	s := strings.TrimSpace(line)
	if len(s) > 1 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	// An empty path would resolve to the current folder: never.
	if s == "" {
		return "", &folderError{shown: line, detail: folderDetailEmpty}
	}
	if !utf8.ValidString(s) {
		return "", &folderError{shown: s, detail: folderDetailText}
	}
	for _, r := range s {
		if text.IsNeutralized(r) {
			return "", &folderError{shown: s, detail: folderDetailText}
		}
	}
	if goos == "windows" {
		if d := windowsPathProblem(s); d != "" {
			return "", &folderError{shown: s, detail: d}
		}
	}
	abs, err := resolveFolder(s, cwd)
	if err != nil {
		return "", &folderError{shown: s, detail: err.Error()}
	}
	return abs, nil
}

func isSep(c byte) bool { return c == '\\' || c == '/' }

func isASCIILetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// windowsPathProblem applies the textual Windows rules of plan §3.5 rule 3 and
// returns the detail of the first one that refuses s, or "".
func windowsPathProblem(s string) string {
	// \\.\ and \\?\ (also with '/'): device and extended paths.
	if len(s) >= 3 && isSep(s[0]) && isSep(s[1]) && (s[2] == '.' || s[2] == '?') && (len(s) == 3 || isSep(s[3])) {
		return folderDetailDevice
	}
	// A colon only at index 1, after an ASCII letter: anything else is an
	// alternate data stream or another unsupported form.
	for i := 0; i < len(s); i++ {
		if s[i] == ':' && !(i == 1 && isASCIILetter(s[0])) {
			return folderDetailColon
		}
	}
	for _, seg := range strings.FieldsFunc(s, func(r rune) bool { return r == '\\' || r == '/' }) {
		if seg == "." || seg == ".." {
			continue // cleaning resolves them
		}
		if strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
			return folderDetailTrailing
		}
		if isReservedWindowsName(seg) {
			return folderDetailReserved
		}
	}
	return ""
}

// Superscript digits that Microsoft's "Naming Files, Paths, and Namespaces"
// also reserves after COM and LPT (SQ-6, approved by D-065).
var superscriptDigits = [...]string{string(rune(0x00b9)), string(rune(0x00b2)), string(rune(0x00b3))}

// isReservedWindowsName applies Go's own rule (internal/filepathlite
// isReservedName): the part before the first '.', with trailing spaces
// removed, is ASCII case-insensitively CON, PRN, AUX, NUL, COM0..COM9,
// LPT0..LPT9, CONIN$ or CONOUT$ (so "CON .txt" is refused), plus COM and LPT
// followed by a superscript one, two or three (SQ-6). It is the rule of the
// copier adapter, written again because this package cannot import it
// (ADR-0002); a table test on both sides keeps them aligned.
func isReservedWindowsName(seg string) bool {
	base, _, _ := strings.Cut(seg, ".")
	base = strings.TrimRight(base, " ")
	up := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r - ('a' - 'A')
		}
		return r
	}, base)
	switch up {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	if len(up) >= 4 && (up[:3] == "COM" || up[:3] == "LPT") {
		rest := up[3:]
		if len(rest) == 1 && rest[0] >= '0' && rest[0] <= '9' {
			return true
		}
		for _, sup := range superscriptDigits {
			if rest == sup {
				return true
			}
		}
	}
	return false
}

// resolveFolder makes s absolute and cleaned. A drive-relative path ("C:foo")
// and a root-relative one ("\foo") are resolved by the system's own rules.
func resolveFolder(s, cwd string) (string, error) {
	var abs string
	switch {
	case filepath.IsAbs(s):
		abs = filepath.Clean(s)
	case filepath.VolumeName(s) != "" || isSep(s[0]):
		a, err := filepath.Abs(s)
		if err != nil {
			return "", errors.New(folderDetailNotAbs)
		}
		abs = a
	case cwd == "":
		return "", errors.New(folderDetailCwd)
	default:
		abs = filepath.Clean(filepath.Join(cwd, s))
	}
	if !filepath.IsAbs(abs) {
		return "", errors.New(folderDetailNotAbs)
	}
	return abs, nil
}

// longestName is the selected repository name with the most UTF-8 bytes, the
// first of equals (spec §4.4 check 3: the longest, not the first).
func longestName(items []model.RepoSnapshot) string {
	longest := ""
	for _, r := range items {
		if len(r.Name) > len(longest) {
			longest = r.Name
		}
	}
	return longest
}

// checkPathLength is validation check 3: on Windows the temporary copy path of
// the longest name, built with the same expression as the copier, is within
// ports.WindowsPathLimit UTF-8 bytes; exactly the limit is accepted.
func checkPathLength(abs, longest string, env folderEnv) error {
	if env.goos != "windows" {
		return nil
	}
	if len(env.joinPath(abs, longest+incompleteSuffix)) > ports.WindowsPathLimit {
		return &folderError{shown: abs, detail: fmt.Sprintf(folderDetailTooLong, longest, ports.WindowsPathLimit)}
	}
	return nil
}

// validateFolder is the folder validation of spec §4.4, in this order and
// stopping at the first failure: (1) it exists and is a directory, a link
// that resolves to one included, or (2) it is missing and its parent is a
// directory; (3) the Windows path length; (4) it can be written, proved by
// creating and removing a check entry. Nothing it creates remains, except on a
// failed removal, which it names (SQ-7).
func validateFolder(abs, longest string, env folderEnv) error {
	exists := false
	switch fi, err := os.Lstat(abs); {
	case err == nil:
		exists = true
		if !fi.IsDir() {
			// A link or junction that resolves to a folder is the user's explicit choice.
			if st, serr := os.Stat(abs); serr != nil || !st.IsDir() {
				return &folderError{shown: abs, detail: folderDetailNotFolder}
			}
		}
	case errors.Is(err, fs.ErrNotExist):
	default:
		return &folderError{shown: abs, detail: folderDetailCannotLook}
	}
	if !exists {
		if pi, err := os.Stat(filepath.Dir(abs)); err != nil || !pi.IsDir() {
			return &folderError{shown: abs, detail: folderDetailNoParent}
		}
	}
	if err := checkPathLength(abs, longest, env); err != nil {
		return err
	}
	if exists {
		return probeExisting(abs, env)
	}
	return probeMissing(abs, env)
}

// probeExisting creates one exclusive check file in the folder (never opens an
// existing entry or follows a link) and removes it with a file-only call.
func probeExisting(abs string, env folderEnv) error {
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return &folderError{shown: abs, detail: folderDetailNotWrite}
	}
	probe := filepath.Join(abs, probePrefix+hex.EncodeToString(rnd[:]))
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return &folderError{shown: abs, detail: folderDetailNotWrite}
	}
	cerr := f.Close()
	if err := env.rmFile(probe); err != nil {
		return &folderError{shown: abs, detail: fmt.Sprintf(folderDetailProbeLeft, probe)}
	}
	if cerr != nil {
		return &folderError{shown: abs, detail: folderDetailNotWrite}
	}
	return nil
}

// probeMissing creates the missing last level (one level, exclusive) and removes
// it with a directory-only call, which fails if anything appeared inside.
func probeMissing(abs string, env folderEnv) error {
	if err := os.Mkdir(abs, 0o777); err != nil {
		return &folderError{shown: abs, detail: folderDetailNotWrite}
	}
	if err := env.rmDir(abs); err != nil {
		return &folderError{shown: abs, detail: fmt.Sprintf(folderDetailProbeLeft, abs)}
	}
	return nil
}

// msgFolderUnusable is the folder error line: %s the sanitized folder, %s the
// failed check. The folder text is the user's own, shown after redaction and
// sanitizing.
const msgFolderUnusable = "the destination folder \"%s\" cannot be used: %s. " +
	"Nothing was copied, deleted or created."

// deleteFailed prints lines to standard error after a discard (every ending that does
// not start the batch discards input once more) and returns exit 1.
func deleteFailed(p *prompter, stderr io.Writer, lines ...string) int {
	discard(p.t)
	printFailure(stderr, deleteName, lines)
	return ExitFailure
}

// chooseFolder is steps 8 of plan §3.2 up to the validation: the folder prompt,
// the parsing and the validation. A signal wins over a validation result
// (QA-P5-13): ctx.Err() is checked before a failure is reported and again after
// a success, so a signal that arrived while the checks ran cancels with exit 4;
// the check entry is removed either way. An unusable folder is exit 1.
func chooseFolder(ctx context.Context, p *prompter, env folderEnv, longest string, secrets []string,
	stderr io.Writer) (abs string, code int, ok bool) {
	line, code, ok := askFolderLine(ctx, p, stderr)
	if !ok {
		return "", code, false
	}
	if env.cwd == "" {
		env.cwd, _ = os.Getwd() // an error leaves it empty; only a relative path needs it
	}
	abs, err := parseFolder(line, env.goos, env.cwd)
	if err == nil {
		err = validateFolder(abs, longest, env)
	}
	if ctx.Err() != nil {
		return "", deleteDialog.cancelled(p, stderr), false
	}
	if err != nil {
		var fe *folderError
		if !errors.As(err, &fe) {
			fe = &folderError{shown: line, detail: folderDetailCannotLook}
		}
		return "", deleteFailed(p, stderr,
			fmt.Sprintf(msgFolderUnusable, safeName(fe.shown, secrets), safeName(fe.detail, secrets))), false
	}
	return abs, ExitSuccess, true
}

// --- the git check (spec §4.4, plan §3.7) ------------------------------------

// msgGitNeeded is the git check failure (exit 1). The minimum comes from the
// port's constants.
var msgGitNeeded = fmt.Sprintf("a local copy needs git %d.%d or later; install or update git, "+
	"or choose nocopy to delete without a copy; nothing was changed.", ports.MinGitMajor, ports.MinGitMinor)

// checkGit runs the git check, only for a copy. The context is checked before
// the check's error is mapped, so a "git --version" ended by an interrupt is
// never reported as "git missing"; a signal that arrived while it ran cancels
// (exit 4) even when the check succeeded. Missing, too old and any other
// failure to run git are exit 1.
func checkGit(ctx context.Context, g ports.GitCheck, p *prompter, stderr io.Writer) (code int, ok bool) {
	if g == nil {
		fmt.Fprintln(stderr, crashMessage)
		return ExitFailure, false
	}
	err := g.CheckGit(ctx)
	if ctx.Err() != nil {
		return deleteDialog.cancelled(p, stderr), false
	}
	if err != nil {
		return deleteFailed(p, stderr, msgGitNeeded), false
	}
	return ExitSuccess, true
}

// --- steps 7 to 8 together ---------------------------------------------------

// askDeleteOperation runs the dialogue before the preview: the copy choice, then
// only for a copy the refusal of unusable names, the folder and the git check
// (plan §3.2 steps 7, 7b, 8). It builds the plan.Operation here and nowhere else:
// plan.Delete() for nocopy, plan.DeleteWithCopy(abs) for copy. ok is true only
// with an operation; otherwise code is the exit status and the message is already
// printed. Nothing is sent to GitHub and nothing remains on disk.
func askDeleteOperation(ctx context.Context, p *prompter, env folderEnv, items []model.RepoSnapshot,
	git ports.GitCheck, secrets []string, stderr io.Writer) (op plan.Operation, code int, ok bool) {
	choice, code, ok := askCopyChoice(ctx, p, stderr)
	if !ok {
		return plan.Operation{}, code, false
	}
	if choice == choiceNoCopy {
		return plan.Delete(), ExitSuccess, true
	}
	if code, refused := refuseIncompleteSuffix(p, items, secrets, stderr); refused {
		return plan.Operation{}, code, false
	}
	abs, code, ok := chooseFolder(ctx, p, env, longestName(items), secrets, stderr)
	if !ok {
		return plan.Operation{}, code, false
	}
	if code, ok := checkGit(ctx, git, p, stderr); !ok {
		return plan.Operation{}, code, false
	}
	return plan.DeleteWithCopy(abs), ExitSuccess, true
}
