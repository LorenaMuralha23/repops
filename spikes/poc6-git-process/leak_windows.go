//go:build windows

package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// leakChecker searches for every form of the fake sentinels (raw, the four
// base64 variants of the value and of "x-access-token:<value>", URL-encoded,
// the header form), byte-wise and ASCII case-insensitively.
type leakChecker struct {
	mu    sync.Mutex
	forms [][]byte
	files int
	texts int
	hits  []string
}

func newLeakChecker(sentinels ...string) *leakChecker {
	l := &leakChecker{}
	for _, s := range sentinels {
		if s == "" {
			continue
		}
		vals := []string{s, url.QueryEscape(s), basicHeader(s)}
		for _, v := range []string{s, "x-access-token:" + s} {
			for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
				vals = append(vals, enc.EncodeToString([]byte(v)))
			}
		}
		for _, v := range vals {
			l.forms = append(l.forms, bytes.ToLower([]byte(v)))
		}
	}
	return l
}

func (l *leakChecker) text(label string, b []byte) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.texts++
	l.mu.Unlock()
	l.match(label, b)
}

func (l *leakChecker) match(label string, b []byte) {
	low := bytes.ToLower(b)
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, f := range l.forms {
		if bytes.Contains(low, f) {
			l.hits = append(l.hits, label)
			return
		}
	}
}

// dir scans every regular file under root.
func (l *leakChecker) dir(label, root string) {
	if l == nil {
		return
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		l.mu.Lock()
		l.files++
		l.mu.Unlock()
		rel, _ := filepath.Rel(root, p)
		l.match(label+":"+filepath.ToSlash(rel), b)
		return nil
	})
}

func (l *leakChecker) summary() string {
	if l == nil {
		return "leak scan: not run"
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.hits) == 0 {
		return fmt.Sprintf("leak scan: 0 hits over %d files and %d texts (%d forms)", l.files, l.texts, len(l.forms))
	}
	return fmt.Sprintf("leak scan: %d HITS over %d files and %d texts: %s", len(l.hits), l.files, l.texts, strings.Join(l.hits, ", "))
}

// scrubber replaces personal and run-specific text before anything is printed.
type scrubber struct{ pairs [][2]string }

func newScrubber() *scrubber {
	s := &scrubber{}
	add := func(from, to string) {
		if from == "" {
			return
		}
		from = strings.TrimRight(from, `\/`)
		s.pairs = append(s.pairs, [2]string{from, to}, [2]string{filepath.ToSlash(from), to})
	}
	add(os.TempDir(), "%TEMP%")
	if lp, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
		add(lp, "%TEMP%")
	}
	add(os.Getenv("USERPROFILE"), "%USERPROFILE%")
	return s
}

func (s *scrubber) add(from, to string) {
	s.pairs = append([][2]string{{from, to}}, s.pairs...)
}

func (s *scrubber) do(t string) string {
	for _, p := range s.pairs {
		t = replaceFold(t, p[0], p[1])
	}
	return t
}

// replaceFold replaces old (ASCII case-insensitive) with new.
func replaceFold(s, old, new string) string {
	if old == "" {
		return s
	}
	lo, lold := strings.ToLower(s), strings.ToLower(old)
	var b strings.Builder
	for {
		i := strings.Index(lo, lold)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		b.WriteString(new)
		s, lo = s[i+len(old):], lo[i+len(old):]
	}
}
