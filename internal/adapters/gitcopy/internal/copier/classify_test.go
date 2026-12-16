package copier

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// gitVersionForLog records the git version in the test log (D-036 safeguard 3).
func gitVersionForLog(t *testing.T) {
	t.Helper()
	out, err := exec.Command("git", "--version").Output()
	if err != nil {
		t.Logf("git --version: %v", err)
		return
	}
	t.Logf("pattern test runs with %s", strings.TrimSpace(string(out)))
}

var fixtureName = regexp.MustCompile(`^(clone|ls-remote)-(.+)-git-(\d+\.\d+\.\d+\.[a-z]+\.\d+)\.txt$`)

// AC-26 (partial, slice 4): every real stderr text recorded in step zero
// (git 2.54.0.windows.1) classifies as the ADR-0006 table says, by the bytes
// of the fixture file.
func TestClassifierOnRecordedFixtures(t *testing.T) {
	gitVersionForLog(t)
	want := map[string]failClass{
		"301":                         classUnclassified,
		"401-always":                  classUnauthorized,
		"401-wrong-token":             classUnauthorized,
		"403-text-plain":              classForbidden,
		"403-on-upload-pack":          classForbidden, // an HTTP 403 on the pack POST, QA-Z5-10
		"stall-too-slow":              classNetwork,   // git's low-speed abort, curl 28, QA-Z5-10
		"404":                         classNotFound,
		"500":                         classUnclassified,
		"closed-connection-info-refs": classNetwork, // "Empty reply from server", D-066
		"closed-connection-mid-pack":  classNetwork,
		"closed-port":                 classNetwork,
		"filename-too-long-224chars":  classLocal, // '$GIT_DIR' too big
		"filename-too-long-257chars":  classLocal,
		"untrusted-certificate":       classNetwork, // the ASCII marker "schannel:" in a non-UTF-8 line
	}
	files, err := filepath.Glob(filepath.Join("testdata", "stderr", "*.txt"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	seen := map[string]bool{}
	for _, f := range files {
		m := fixtureName.FindStringSubmatch(filepath.Base(f))
		if m == nil {
			t.Errorf("unexpected fixture name %s", f)
			continue
		}
		w, ok := want[m[2]]
		if !ok {
			t.Errorf("fixture case %q has no expectation", m[2])
			continue
		}
		seen[m[2]] = true
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		got := classify(b, nil, "windows", nil)
		if got.class != w {
			t.Errorf("%s (git %s): class %d, want %d", filepath.Base(f), m[3], got.class, w)
		}
		if got.detail.IsEmpty() {
			t.Errorf("%s: empty detail", filepath.Base(f))
		}
	}
	for k := range want {
		if !seen[k] {
			t.Errorf("no fixture for %q", k)
		}
	}
}

func TestClassifierPatterns(t *testing.T) {
	gitVersionForLog(t)
	tmp := `C:\Users\x\Temp\dest\repo.repops-incomplete`
	for _, tc := range []struct {
		name   string
		stderr string
		want   failClass
	}{
		{"401 username", "fatal: could not read Username for 'https://github.com': terminal prompts disabled\n", classUnauthorized},
		{"401 auth failed", "remote: Invalid username or password.\nfatal: Authentication failed for 'https://github.com/o/r.git/'\n", classUnauthorized},
		{"401 status", "fatal: unable to access 'u': The requested URL returned error: 401\n", classUnauthorized},
		{"403 first", "fatal: unable to access 'u': The requested URL returned error: 403\n", classForbidden},
		{"403 later", "error: RPC failed; HTTP 403 curl 22 The requested URL returned error: 403\n", classForbidden},
		{"both 401 and 403", "returned error: 401\nreturned error: 403\n", classUnclassified},
		{"not found", "fatal: repository 'https://github.com/o/r.git/' not found\n", classNotFound},
		{"server text is never matched", "remote: Permission denied\nremote: No space left on device\nremote: returned error: 403\n", classUnclassified},
		{"server text with a real network line", "remote: returned error: 401\nfatal: unable to access 'u': Could not resolve host: github.com\n", classNetwork},
		{"no space", "error: unable to write file x: No space left on device\n", classLocal},
		{"long filename", "fatal: cannot create 'x': Filename too long\n", classLocal},
		{"permission with the temp path", "fatal: could not create work tree dir 'C:/Users/x/Temp/dest/repo.repops-incomplete': Permission denied\n", classLocal},
		{"permission, other path", "fatal: could not create work tree dir 'D:/elsewhere': Permission denied\n", classUnclassified},
		{"permission without a path", "Permission denied (publickey).\n", classUnclassified},
		{"resolve", "fatal: unable to access 'u': Could not resolve host: github.com\n", classNetwork},
		{"connect", "fatal: unable to access 'u': Failed to connect to github.com port 443\n", classNetwork},
		{"timeout", "fatal: unable to access 'u': Connection timed out after 300000 milliseconds\n", classNetwork},
		{"operation timed out", "fatal: unable to access 'u': Operation timed out after 10001 milliseconds\n", classNetwork},
		{"too slow", "error: RPC failed; curl 28 Operation too slow. Less than 1 bytes/sec transferred the last 10 seconds\n", classNetwork},
		{"empty reply", "fatal: unable to access 'u': Empty reply from server\n", classNetwork},
		{"ssl", "fatal: unable to access 'u': SSL certificate problem: unable to get local issuer certificate\n", classNetwork},
		{"schannel marker, localized rest", "fatal: unable to access 'u': schannel: SEC_E_UNTRUSTED_ROOT (0x80090325) - \xe7\xe3o \xe9\n", classNetwork},
		{"rpc failed no status", "error: RPC failed; curl 18 transfer closed with outstanding read data remaining\n", classNetwork},
		{"rpc failed with a status", "error: RPC failed; HTTP 500 curl 22 The requested URL returned error: 500\n", classUnclassified},
		{"early eof", "fatal: early EOF\n", classNetwork},
		{"hung up", "fatal: the remote end hung up unexpectedly\n", classNetwork},
		{"hung up with a status", "fatal: the remote end hung up unexpectedly\nerror: HTTP 502 from proxy\n", classUnclassified},
		{"500", "remote: Internal Server Error\nfatal: unable to access 'u': The requested URL returned error: 500\n", classUnclassified},
		{"301", "fatal: unable to access 'u': The requested URL returned error: 301\n", classUnclassified},
		{"crash text", "Segmentation fault\n", classUnclassified},
		{"no stderr", "", classUnclassified},
		{"crlf", "fatal: unable to access 'u': Could not resolve host: github.com\r\n", classNetwork},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := classify([]byte(tc.stderr), []string{tmp, `C:\Users\x\Temp\dest`}, "windows", nil).class; got != tc.want {
				t.Errorf("class %d, want %d", got, tc.want)
			}
		})
	}
}

// QA-Z5-7: a name inside the quoted URL never reads as a network cause.
func TestClassifierIgnoresQuotedURLText(t *testing.T) {
	for _, name := range []string{"SSL-notes", "ssl", "schannel:x", "early-EOF-fixes", "Failed-to-connect"} {
		stderr := "remote: Internal Server Error\nfatal: unable to access 'https://github.com/o/" + name + ".git/': The requested URL returned error: 500\n"
		if got := classify([]byte(stderr), nil, "linux", nil).class; got != classUnclassified {
			t.Errorf("repository %q: class %d, want unclassified", name, got)
		}
	}
	// The same words outside quotes still count.
	if got := classify([]byte("fatal: SSL connect error\n"), nil, "linux", nil).class; got != classNetwork {
		t.Errorf("unquoted SSL: class %d", got)
	}
}

// QA-P5-16: git prints Windows paths as C:/..., any case.
func TestClassifierPathNormalization(t *testing.T) {
	line := "fatal: could not create work tree dir 'c:/users/x/temp/dest/repo.repops-incomplete': Permission denied\n"
	paths := []string{`C:\Users\X\Temp\dest\repo.repops-incomplete`}
	if got := classify([]byte(line), paths, "windows", nil).class; got != classLocal {
		t.Errorf("windows: class %d", got)
	}
	if got := classify([]byte(line), paths, "linux", nil).class; got != classUnclassified {
		t.Errorf("linux compares case-sensitively: class %d", got)
	}
}

func TestClassifierDetail(t *testing.T) {
	const tok = "FAKE-SENTINEL-0123456789abcdef"
	stderr := "line one\nline two\n\nline three " + tok + "\nline four\x1b[31m\nfatal: last " + tok + "\n"
	d := classify([]byte(stderr), nil, "linux", []string{tok}).detail.String()
	if strings.Contains(d, tok) || strings.Contains(d, "line two") || strings.Contains(d, "\x1b") {
		t.Errorf("detail = %q", d)
	}
	if !strings.Contains(d, "line four") || !strings.Contains(d, "fatal: last [REDACTED]") {
		t.Errorf("detail = %q", d)
	}
	if n := strings.Count(d, "; "); n != 2 {
		t.Errorf("want the last three non-empty lines, got %q", d)
	}
	// A non-UTF-8 schannel line becomes valid text.
	d = classify([]byte("schannel: \xe7\xe3o\n"), nil, "windows", nil).detail.String()
	if !strings.Contains(d, "schannel:") || !strings.ContainsRune(d, 0xfffd) {
		t.Errorf("detail = %q", d)
	}
}

// QA-S4-5: server-supplied text must not choose the class. A CR ends a segment
// as well as an LF; a line that starts as server text ("remote:" or the ERR
// packet "fatal: remote error:") stays server text up to its LF, whatever a CR
// inside it says; a bare "SSL" in an unquoted reference name is not a network
// cause. Every case fails closed (unclassified) or keeps git's own class.
func TestClassifierHardening(t *testing.T) {
	gitVersionForLog(t)
	for _, tc := range []struct {
		name   string
		stderr string
		want   failClass
	}{
		{"server text after a CR in a remote line", "remote: hello\rfatal: could not read Username for 'x': terminal prompts disabled\n", classUnclassified},
		{"server text after a CR in an ERR packet line", "fatal: remote error: oops\rfatal: unable to access 'u': The requested URL returned error: 403\n", classUnclassified},
		{"ERR packet text alone", "fatal: remote error: returned error: 401\n", classUnclassified},
		{"ERR packet text with a network cause", "fatal: remote error: Could not resolve host: x\n", classUnclassified},
		{"git's own line after a CR", "Receiving objects: 50%\rfatal: unable to access 'u': Could not resolve host: x\n", classNetwork},
		{"git's own line before a CR", "fatal: unable to access 'u': Could not resolve host: x\rmore\n", classNetwork},
		{"a remote segment after a CR is server text", "error: x\rremote: returned error: 401\n", classUnclassified},
		{"bare SSL in an unquoted reference name", "warning: ignoring broken ref refs/heads/SSL\n", classUnclassified},
		{"SSL as the last word", "warning: ref SSL\n", classUnclassified},
		{"SSL certificate problem", "fatal: unable to access 'u': SSL certificate problem: x\n", classNetwork},
		{"SSL_ERROR_SYSCALL", "fatal: unable to access 'u': OpenSSL SSL_connect: SSL_ERROR_SYSCALL in connection to x:443\n", classNetwork},
		{"SSL routines", "error:0A000126:SSL routines::unexpected eof while reading\n", classNetwork},
		{"SSL connect error", "fatal: SSL connect error\n", classNetwork},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := classify([]byte(tc.stderr), nil, "linux", nil).class; got != tc.want {
				t.Errorf("class %d, want %d", got, tc.want)
			}
		})
	}
	// The CR splits the detail too, and the sentinel is redacted in every part.
	const tok = "FAKE-SENTINEL-0123456789abcdef"
	d := classify([]byte("a\rb "+tok+"\rc\n"), nil, "linux", []string{tok}).detail.String()
	if strings.Contains(d, tok) || !strings.Contains(d, "[REDACTED]") {
		t.Errorf("detail %q", d)
	}
}
