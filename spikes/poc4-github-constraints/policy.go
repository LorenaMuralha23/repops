package main

// Repository and endpoint allowlist for PoC-4 (Issue #8). Throwaway.
//
// The ONLY repositories this spike may read through the API or change are:
//   - yeahOkLu23/repops-e2e-poc3-k7m2q9 (kept from PoC-3 for PoC-4, D-029)
//   - yeahOkLu23/repops-e2e-poc4-<3-12 lowercase letters/digits>
//
// New names (create, rename target) must be repops-e2e-poc4-<suffix>.
// The checks run twice: in the command layer (before the token is loaded)
// and in the HTTP transport (before any connection), including the JSON body.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const poc3Repo = "repops-e2e-poc3-k7m2q9"

var (
	poc4Name = regexp.MustCompile(`^repops-e2e-poc4-[a-z0-9]{3,12}$`)
	digits   = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
)

// allowedRepo reports whether owner/name may be read or changed.
func allowedRepo(owner, name string) error {
	if owner != expectedLogin {
		return fmt.Errorf("owner %q is not %q", sanitize(owner), expectedLogin)
	}
	if name == poc3Repo || poc4Name.MatchString(name) {
		return nil
	}
	return fmt.Errorf("repository %q is not allowed (only %s or repops-e2e-poc4-<3-12 lowercase letters/digits>)", sanitize(name), poc3Repo)
}

// allowedNewName reports whether name may be used to create or rename to.
func allowedNewName(name string) error {
	if poc4Name.MatchString(name) {
		return nil
	}
	return fmt.Errorf("new name %q is not allowed (only repops-e2e-poc4-<3-12 lowercase letters/digits>)", sanitize(name))
}

// splitRepoPath parses "/repos/{owner}/{name}" exactly (no extra segments,
// no escapes, no query).
func splitRepoPath(u *url.URL) (owner, name string, ok bool) {
	if u.RawQuery != "" || u.EscapedPath() != u.Path {
		return "", "", false
	}
	parts := strings.Split(u.Path, "/")
	if len(parts) != 4 || parts[0] != "" || parts[1] != "repos" || parts[2] == "" || parts[3] == "" {
		return "", "", false
	}
	return parts[2], parts[3], true
}

// checkAPIRequest is the endpoint allowlist for calls with an approved token.
func checkAPIRequest(method string, u *url.URL, body []byte) error {
	if u.RawQuery != "" || u.EscapedPath() != u.Path {
		return fmt.Errorf("query strings and escaped paths are not allowed")
	}
	switch {
	case method == http.MethodGet && strings.HasPrefix(u.Path, "/repositories/"):
		if !digits.MatchString(strings.TrimPrefix(u.Path, "/repositories/")) {
			return fmt.Errorf("invalid repository id path")
		}
		return noBody(body)
	case method == http.MethodPost && u.Path == "/user/repos":
		return checkCreateBody(body)
	case strings.HasPrefix(u.Path, "/repos/"):
		owner, name, ok := splitRepoPath(u)
		if !ok {
			return fmt.Errorf("only /repos/{owner}/{name} is allowed")
		}
		if err := allowedRepo(owner, name); err != nil {
			return err
		}
		switch method {
		case http.MethodGet, http.MethodDelete:
			return noBody(body)
		case http.MethodPatch:
			return checkPatchBody(body)
		}
		return fmt.Errorf("method not allowed on a repository")
	}
	return fmt.Errorf("endpoint not allowed")
}

func noBody(body []byte) error {
	if len(bytes.TrimSpace(body)) != 0 {
		return fmt.Errorf("unexpected request body")
	}
	return nil
}

func decodeObject(body []byte) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&m); err != nil || m == nil {
		return nil, fmt.Errorf("body must be a JSON object")
	}
	if dec.More() {
		return nil, fmt.Errorf("body must be a single JSON object")
	}
	return m, nil
}

// checkPatchBody: exactly ONE of visibility (public|private), archived
// (bool) or name (a poc4 name) per PATCH, so each request tests one thing.
func checkPatchBody(body []byte) error {
	m, err := decodeObject(body)
	if err != nil {
		return err
	}
	if len(m) != 1 {
		return fmt.Errorf("PATCH must change exactly one field")
	}
	for k, v := range m {
		switch k {
		case "visibility":
			var s string
			if json.Unmarshal(v, &s) != nil || (s != "public" && s != "private") {
				return fmt.Errorf("visibility must be public or private")
			}
		case "archived":
			var b bool
			if json.Unmarshal(v, &b) != nil {
				return fmt.Errorf("archived must be a boolean")
			}
		case "name":
			var s string
			if json.Unmarshal(v, &s) != nil {
				return fmt.Errorf("name must be a string")
			}
			if err := allowedNewName(s); err != nil {
				return err
			}
		default:
			return fmt.Errorf("PATCH field %q not allowed", sanitize(k))
		}
	}
	return nil
}

// checkCreateBody: only private repositories with a poc4 name, no content.
func checkCreateBody(body []byte) error {
	m, err := decodeObject(body)
	if err != nil {
		return err
	}
	allowed := map[string]bool{"name": true, "private": true, "auto_init": true, "description": true}
	for k := range m {
		if !allowed[k] {
			return fmt.Errorf("create field %q not allowed", sanitize(k))
		}
	}
	var w struct {
		Name     string `json:"name"`
		Private  *bool  `json:"private"`
		AutoInit bool   `json:"auto_init"`
	}
	if json.Unmarshal(body, &w) != nil {
		return fmt.Errorf("invalid create body")
	}
	if err := allowedNewName(w.Name); err != nil {
		return err
	}
	if w.Private == nil || !*w.Private {
		return fmt.Errorf("created repositories must be private")
	}
	if w.AutoInit {
		return fmt.Errorf("created repositories must be empty (auto_init=false)")
	}
	return nil
}
