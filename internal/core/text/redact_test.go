package text

import (
	"encoding/base64"
	"net/url"
	"testing"
)

// Not token-shaped, so only the explicit forms can hide them. The first one
// is chosen so that every encoding of it differs from the others.
const (
	redactFirst  = "s>>?value~/+ 1=?"
	redactSecond = "second-secret-value"
)

func TestRedactForms(t *testing.T) { // NFR-01, NFR-02; UC-06 §6 and plan §6.5
	b := []byte(redactFirst)
	git := []byte("x-access-token:" + redactFirst)
	forms := map[string]string{
		"raw":                  redactFirst,
		"base64 std":           base64.StdEncoding.EncodeToString(b),
		"base64 raw std":       base64.RawStdEncoding.EncodeToString(b),
		"base64 url":           base64.URLEncoding.EncodeToString(b),
		"base64 raw url":       base64.RawURLEncoding.EncodeToString(b),
		"url encoded":          url.QueryEscape(redactFirst),
		"git header":           base64.StdEncoding.EncodeToString(git),
		"git header, raw std":  base64.RawStdEncoding.EncodeToString(git),
		"git header, url":      base64.URLEncoding.EncodeToString(git),
		"git header, raw url":  base64.RawURLEncoding.EncodeToString(git),
		"second secret":        redactSecond,
		"second in git header": base64.StdEncoding.EncodeToString([]byte("x-access-token:" + redactSecond)),
	}
	for name, form := range forms {
		t.Run(name, func(t *testing.T) {
			// Exact output: nothing of the form may be left around the mark.
			got := Redact("a "+form+" b "+form+".", []string{"", redactFirst, redactSecond})
			if want := "a " + Redacted + " b " + Redacted + "."; got != want {
				t.Errorf("Redact = %q, want %q", got, want)
			}
		})
	}
}

func TestRedactTokenShapes(t *testing.T) {
	got := Redact("x ghu_abc123 gho_a ghp_b ghs_c ghr_d github_pat_11A_b y", nil)
	want := "x " + Redacted + " " + Redacted + " " + Redacted + " " + Redacted + " " + Redacted + " " + Redacted + " y"
	if got != want {
		t.Errorf("Redact = %q, want %q", got, want)
	}
}

func TestRedactLeavesOtherText(t *testing.T) {
	const in = "owner/name: Repository was archived so is read-only. (x-access-token)\n"
	if got := Redact(in, []string{"", redactFirst}); got != in {
		t.Errorf("Redact = %q, want it unchanged", got)
	}
}
