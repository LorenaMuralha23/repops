package copier

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/model"
)

// D-036 safeguard 2 (UC-05 plan §11.3, D-037): one read-only
//
//	git ls-remote --heads --tags -- https://github.com/<owner>/<name>.git
//
// through the production isolation with a freshly generated invalid token, to see
// which class the classifier gives to what github.com really answers, with the
// 401 pattern still a Hypothesis until then. Written in slice 8, NOT run: it
// needs the owner's approval of the exact command line first (P-10, D-037), which
// is shown by Safeguard2CommandLine. It prints only the classifier's class and the
// git version.
//
// The test below is gated by REPOPS_GIT_SAFEGUARD2=1 and by the repository
// REPOPS_GIT_SAFEGUARD2_REPO=<owner>/<name> (a fixture of the machine account,
// never a personal repository). Without both, it skips and nothing leaves the
// computer. The token is "gho_" plus 36 random characters made here and never a
// real one; it is not read from anywhere and not written anywhere. The logic is in
// RunSafeguard2 so that copier_test can check it offline with a stand-in git.

const (
	Safeguard2Env     = "REPOPS_GIT_SAFEGUARD2"
	Safeguard2RepoEnv = "REPOPS_GIT_SAFEGUARD2_REPO"
)

// Safeguard2Result is all the helper reports.
type Safeguard2Result struct {
	// Class is the classifier's class of the git failure: "credential rejected
	// (401)", "remote forbidden (403)", "repository not found (404)", "local file
	// system", "network" or "unclassified"; "no failure" if git succeeded (a
	// public repository answers an anonymous read; the token is then irrelevant).
	Class string
	// GitVersion is the first line of "git --version".
	GitVersion string
}

// Safeguard2Token is a freshly generated invalid token of the shape of a GitHub
// user token: "gho_" and 36 random letters and digits.
func Safeguard2Token() (string, error) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	var b strings.Builder
	b.WriteString("gho_")
	for i := 0; i < 36; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		b.WriteByte(alphabet[n.Int64()])
	}
	return b.String(), nil
}

// Safeguard2CommandLine is the exact git command line the helper runs (the
// isolation around it is the production one, plan §5.3).
func Safeguard2CommandLine(c *Copier, owner, name string) string {
	return "git " + strings.Join(safeguard2Args(c, owner, name), " ")
}

func safeguard2Args(c *Copier, owner, name string) []string {
	return []string{"ls-remote", "--heads", "--tags", "--", c.repoURL(model.RepoSnapshot{Owner: owner, Name: name})}
}

// RunSafeguard2 runs the one read-only ls-remote with token through c's isolation
// and returns the class and the git version. It refuses an owner or a name that is
// not a single valid path segment.
func RunSafeguard2(ctx context.Context, c *Copier, owner, name, token string) (Safeguard2Result, error) {
	if !validSegment(owner) || !validSegment(name) {
		return Safeguard2Result{}, fmt.Errorf("owner and name must each be one valid path segment")
	}
	if err := c.CheckGit(ctx); err != nil {
		return Safeguard2Result{}, fmt.Errorf("git: %w", err)
	}
	var out Safeguard2Result
	ver := c.run(ctx, runSpec{git: c.gitPath(), args: []string{"--version"}, timeout: cmdVersion.timeout(), stdoutCap: 1 << 20})
	if ver.exitCode == 0 {
		out.GitVersion = strings.TrimSpace(strings.SplitN(string(ver.stdout), "\n", 2)[0])
	}
	res := c.run(ctx, runSpec{git: c.gitPath(), network: true, token: token, args: safeguard2Args(c, owner, name),
		timeout: cmdLsRemote.timeout(), stdoutCap: c.refCap})
	f := c.judge(res, cmdLsRemote, nil, []string{token})
	names := map[failKind]string{fkInterrupted: "interrupted", fkUnauthorized: "credential rejected (401)",
		fkForbidden: "remote forbidden (403)", fkNotFound: "repository not found (404)", fkLocal: "local file system",
		fkNetwork: "network", fkUnclassified: "unclassified"}
	switch {
	case f == nil:
		out.Class = "no failure"
	default:
		out.Class = names[f.kind]
	}
	return out, nil
}

// TestGitSafeguard2 is the gated entry point. Run it only after the owner
// approved the command line printed by its own skip message.
func TestGitSafeguard2(t *testing.T) {
	if os.Getenv(Safeguard2Env) != "1" {
		t.Skip("D-036 safeguard 2: not run. It makes ONE read-only request to github.com and needs the owner's approval of " +
			"its exact command line first (UC-05 plan §11.3, D-037). Set " + Safeguard2Env + "=1 and " + Safeguard2RepoEnv +
			"=<machine account>/<fixture> only after that approval; the command line is: " +
			Safeguard2CommandLine(New(Production()), "<owner>", "<name>"))
	}
	owner, name, ok := strings.Cut(os.Getenv(Safeguard2RepoEnv), "/")
	if !ok {
		t.Fatalf("%s must be <owner>/<name>", Safeguard2RepoEnv)
	}
	token, err := Safeguard2Token()
	if err != nil {
		t.Fatal(err)
	}
	res, err := RunSafeguard2(context.Background(), New(Production()), owner, name, token)
	if err != nil {
		t.Fatal(err)
	}
	// Only the class and the git version, nothing else.
	fmt.Printf("D-036 safeguard 2: classifier class %q; %s\n", res.Class, res.GitVersion)
}
