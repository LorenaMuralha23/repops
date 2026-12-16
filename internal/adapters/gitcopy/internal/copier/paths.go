package copier

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

const (
	// tempSuffix marks the temporary folder of a copy in progress (ADR-0006 item 6).
	tempSuffix = ".repops-incomplete"
	// windowsPathLimit is the longest temporary path, in UTF-8 bytes, that git
	// for Windows accepts (ADR-0006 PoC-3 outcome (c), D-034, D-035). It is the
	// constant the command's folder check uses too.
	windowsPathLimit = ports.WindowsPathLimit
)

// copyPaths are the paths of one copy.
type copyPaths struct {
	dest, temp, target string
}

// hasIncompleteSuffix reports whether name ends with ".repops-incomplete",
// compared ASCII case-insensitively.
func hasIncompleteSuffix(name string) bool {
	if len(name) < len(tempSuffix) {
		return false
	}
	return strings.EqualFold(name[len(name)-len(tempSuffix):], tempSuffix) &&
		isASCII(name[len(name)-len(tempSuffix):])
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// validSegment: one path segment of ASCII letters, digits, '.', '-' and '_',
// not empty, not "." and not ".." (spec §4.10). It is the same rule as the
// GitHub adapter's, which this package must not import.
func validSegment(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

// isReservedWindowsName applies Go's own rule (internal/filepathlite
// isReservedName): the part before the first '.', with trailing spaces
// removed, is ASCII case-insensitively CON, PRN, AUX, NUL, COM0..COM9,
// LPT0..LPT9, CONIN$ or CONOUT$ (UC-05 plan §3.5 rule 3, QA-P5-10).
func isReservedWindowsName(seg string) bool {
	base, _, _ := strings.Cut(seg, ".")
	base = strings.TrimRight(base, " ")
	// COM and LPT followed by a superscript one, two or three (U+00B9, U+00B2,
	// U+00B3) are reserved too (Microsoft's "Naming Files, Paths, and
	// Namespaces"; SQ-6, D-065, QA-S6-6). A repository name is ASCII only, so
	// only a destination folder can hold them.
	if len(base) > 3 && isASCII(base[:3]) {
		if up := strings.ToUpper(base[:3]); up == "COM" || up == "LPT" {
			for _, sup := range superscriptDigits {
				if base[3:] == sup {
					return true
				}
			}
		}
	}
	if !isASCII(base) {
		return false // strings.ToUpper would fold some non-ASCII letters to ASCII
	}
	switch up := strings.ToUpper(base); up {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	default:
		if len(up) == 4 && (up[:3] == "COM" || up[:3] == "LPT") && up[3] >= '0' && up[3] <= '9' {
			return true
		}
	}
	return false
}

// superscriptDigits are the superscript one, two and three (U+00B9, U+00B2,
// U+00B3), written from code points.
var superscriptDigits = [...]string{string(rune(0x00b9)), string(rune(0x00b2)), string(rune(0x00b3))}

// nameProblem reports whether the copier refuses owner and name before it
// touches anything (plan §5.5 step 1, first part).
func nameProblem(owner, name, goos string) bool {
	if !validSegment(owner) || !validSegment(name) || hasIncompleteSuffix(name) {
		return true
	}
	if goos == "windows" && (isReservedWindowsName(name) || strings.HasSuffix(name, ".")) {
		return true
	}
	return false
}

// destNameProblem: on Windows a segment of the destination, after the volume
// (a drive or a share), is a reserved device name (by the same rule as
// repository names, superscript names included) or ends in a dot or a space.
// Every segment is checked, not only the last one, as the command does
// (QA-S6-6, QA-S7-5). A drive or share root has no such segment.
func destNameProblem(dest string) bool {
	rest := strings.TrimPrefix(dest, filepath.VolumeName(dest))
	for _, seg := range strings.FieldsFunc(rest, func(r rune) bool { return r == '\\' || r == '/' }) {
		if seg == "." || seg == ".." {
			continue
		}
		if isReservedWindowsName(seg) || strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
			return true
		}
	}
	return false
}

// entryKind is the type of an existing path, decided by an allowlist of two
// types (QA-P5-8): anything else is entryOther and is never followed.
type entryKind int

const (
	entryMissing entryKind = iota
	entryFile
	entryDir
	entryOther
)

// kindOf returns the kind of path by Lstat. A junction (ModeIrregular), a
// symbolic link, any other reparse point, a device, a pipe and a socket are
// entryOther; the decision does not depend on how the Go version reports a
// junction.
func kindOf(path string) (entryKind, error) {
	fi, err := os.Lstat(path)
	switch {
	case err == nil:
	case errors.Is(err, fs.ErrNotExist):
		return entryMissing, nil
	default:
		return entryOther, err
	}
	switch fi.Mode().Type() {
	case 0:
		return entryFile, nil
	case fs.ModeDir:
		return entryDir, nil
	}
	return entryOther, nil
}

// dirIsEmpty reports whether the directory has no entry.
func dirIsEmpty(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	_, err = f.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		return true, nil
	}
	return false, err
}

func preCheck(p ports.PreCheck) ports.CopyResult {
	return ports.CopyResult{Status: ports.CopyPreCheck, PreCheck: p}
}

func localError(msg string) ports.CopyResult {
	return ports.CopyResult{Status: ports.CopyLocalError, Text: text.Sanitize(msg)}
}

// preChecks runs the name, destination and entry pre-checks of plan §5.5 steps
// 1 to 3. None of them starts git. It creates only the last level of dest, and
// only when it is missing (S-10). onTempFolder is called, for a leftover
// temporary folder, only after the type of every entry was decided.
func (c *Copier) preChecks(dest string, r model.RepoSnapshot, onTempFolder func(string)) (copyPaths, ports.CopyResult, bool) {
	// Step 1: names and paths, nothing touched.
	if nameProblem(r.Owner, r.Name, c.goos) {
		return copyPaths{}, preCheck(ports.PreCheckInvalidName), false
	}
	if !filepath.IsAbs(dest) {
		return copyPaths{}, localError("destination folder is not an absolute path"), false
	}
	dest = filepath.Clean(dest)
	p := copyPaths{dest: dest,
		temp:   filepath.Join(dest, r.Name+tempSuffix),
		target: filepath.Join(dest, r.Name)}
	for _, entry := range []string{p.temp, p.target} {
		if filepath.Dir(filepath.Clean(entry)) != dest {
			return copyPaths{}, preCheck(ports.PreCheckOutsideDestination), false
		}
	}
	if c.goos == "windows" && len(p.temp) > windowsPathLimit {
		return copyPaths{}, preCheck(ports.PreCheckPathTooLong), false
	}

	// Defense in depth for the destination's own name (QA-S4-7): the command
	// refuses these before it asks for a copy, and the adapter must not create
	// them either. Nothing is touched.
	if c.goos == "windows" && destNameProblem(dest) {
		return copyPaths{}, localError("destination folder name is not valid on Windows"), false
	}

	// Step 2: the destination. Only its last level may be created.
	switch kind, err := kindOf(dest); {
	case err != nil:
		return copyPaths{}, localError("destination folder: " + err.Error()), false
	case kind == entryMissing:
		if err := os.Mkdir(dest, 0o777); err != nil {
			return copyPaths{}, localError("destination folder: " + err.Error()), false
		}
	default:
		// A link or junction to a folder is allowed as the destination itself (SQ-5).
		if fi, err := os.Stat(dest); err != nil || !fi.IsDir() {
			return copyPaths{}, localError("destination is not a folder"), false
		}
	}

	// Step 3: entry pre-checks. The type of both entries is decided first.
	tempKind, err := kindOf(p.temp)
	if err != nil {
		return copyPaths{}, localError("temporary folder: " + err.Error()), false
	}
	targetKind, err := kindOf(p.target)
	if err != nil {
		return copyPaths{}, localError("target folder: " + err.Error()), false
	}
	if tempKind == entryOther || targetKind == entryOther {
		return copyPaths{}, preCheck(ports.PreCheckOutsideDestination), false
	}
	switch {
	case tempKind == entryDir:
		if onTempFolder != nil {
			onTempFolder(p.temp)
		}
		res := preCheck(ports.PreCheckTempExists)
		res.TempFolder = p.temp
		return copyPaths{}, res, false
	case tempKind == entryFile:
		return copyPaths{}, preCheck(ports.PreCheckTargetNotEmpty), false
	case targetKind == entryFile:
		return copyPaths{}, preCheck(ports.PreCheckTargetNotEmpty), false
	case targetKind == entryDir:
		empty, err := dirIsEmpty(p.target)
		if err != nil {
			return copyPaths{}, localError("target folder: " + err.Error()), false
		}
		if !empty {
			return copyPaths{}, preCheck(ports.PreCheckTargetNotEmpty), false
		}
	}
	return p, ports.CopyResult{}, true
}
