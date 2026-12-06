package main

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"unicode/utf16"
)

// tokenShape matches GitHub token formats (gho_, ghu_, ghr_, ghp_, ghs_,
// github_pat_). Used to catch any token, not only the currently stored one.
var tokenShape = regexp.MustCompile(`gh[oprsu]_[A-Za-z0-9_]{20,}|github_pat_[A-Za-z0-9_]{20,}`)

const maxLeakFile = 64 << 20

// cmdLeakcheck implements the PoC-2 exit criterion "the token never appears
// in stdout/stderr, logs or any file the PoC creates". It counts matches and
// prints only counts and file names, never a value.
func (a *App) cmdLeakcheck(ctx context.Context, paths []string) int {
	c, _, code, ok := a.loadGuarded(ctx, "leakcheck", true)
	if !ok {
		return code
	}
	needles := [][]byte{[]byte(c.Access.Reveal())}
	if !c.Refresh.Empty() {
		needles = append(needles, []byte(c.Refresh.Reveal()))
	}
	c = Credential{}
	total, files := 0, 0
	for _, root := range paths {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				fmt.Fprintf(a.Err, "skip %s: %v\n", sanitize(p), err)
				return nil
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			info, err := d.Info()
			if err != nil || !info.Mode().IsRegular() || info.Size() > maxLeakFile {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				fmt.Fprintf(a.Err, "skip %s: %v\n", sanitize(p), err)
				return nil
			}
			files++
			n := countLeaks(data, needles)
			if n > 0 {
				fmt.Fprintf(a.Out, "MATCH: %s contains %d token occurrence(s)\n", sanitize(p), n)
			}
			total += n
			return nil
		})
		if err != nil {
			fmt.Fprintf(a.Err, "walk %s: %v\n", sanitize(root), err)
		}
	}
	fmt.Fprintf(a.Out, "leakcheck: scanned %d file(s); stored-token or token-shaped matches: %d\n", files, total)
	if total > 0 {
		return exitFailure
	}
	return exitOK
}

// countLeaks counts stored-token occurrences plus token-shaped strings in
// data, decoding UTF-16LE first when the file has a BOM (Windows PowerShell 5
// transcripts). Token-shaped hits that are also stored-token hits are not
// double-counted: the larger of the two counts is used.
func countLeaks(data []byte, needles [][]byte) int {
	if len(data) >= 2 && data[0] == 0xff && data[1] == 0xfe {
		u := make([]uint16, 0, len(data)/2)
		for i := 2; i+1 < len(data); i += 2 {
			u = append(u, uint16(data[i])|uint16(data[i+1])<<8)
		}
		data = []byte(string(utf16.Decode(u)))
	}
	exact := 0
	for _, n := range needles {
		if len(n) > 0 {
			exact += bytes.Count(data, n)
		}
	}
	shaped := len(tokenShape.FindAllIndex(data, -1))
	if shaped > exact {
		return shaped
	}
	return exact
}
