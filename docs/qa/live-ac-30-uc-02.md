# UC-02 AC-30 — Live Read-Only Listing on the Machine Account

- **Date:** 2026-12-07
- **Executed by:** owner (manual run), using the corrected procedure from [validation-uc-02-slice-3.md](validation-uc-02-slice-3.md) (QA-V42)
- **Build:** branch `feat/10-slice3-list-command` (commit `1876cd4`, merged as PR #30), Windows, Go 1.27.4, `GOTOOLCHAIN=local`, binary built in a temporary folder outside the repository
- **Account:** machine account `yeahOkLu23` only (D-026); connected with `repo` only
- **Fixtures (owner-created, owner-approved write):** one repository with a root README and one non-empty repository without README
- **Status:** Validated (live)

Evidence is recorded as counts and pass/fail only; no repository names besides the two fixtures, and no device codes.

## Results

| Check | Expected | Observed | Result |
|---|---|---|---|
| `logout` before the run | no stored credential | "Not connected: no stored GitHub credential was found." + revocation notice | Pass |
| `login` | connected as the machine account | "Connected to GitHub as yeahOkLu23." | Pass |
| `list` exit code | 0 | 0 | Pass |
| stderr during `list` | empty | 0 bytes | Pass |
| Blank line before the total | yes | `True` | Pass |
| Total line | matches the owner's expected set | "3 repositories" | Pass |
| Names vs owner-noted set (`Compare-Object -CaseSensitive`) | no difference | no output | Pass |
| Fixture with README | `README: yes` | `README: yes` | Pass |
| Fixture without README | `README: no` | `README: no` | Pass |
| Token leak scan (`gh[opsur]_`, `github_pat_`, `Bearer`) on stdout/stderr | no match | `False` | Pass |
| `logout` | credential removed + notice | "Logged out: the GitHub credential was removed from this computer." + notice | Pass |
| `list` after logout (FR-03 / FR-32 live) | exit 1, "not connected" + how to connect | exit 1; "repops list: not connected to GitHub: no stored GitHub credential was found." / "repops list: Run \"repops login\" to connect." | Pass |
| Temporary folder removed | removed | removed | Pass |

PowerShell's `NativeCommandError` decoration around the stderr line is expected with `2>&1` and is not RepOps output.

## Limitations

- FR-07 (organization/collaborator exclusion) and FR-05 at ≥150 repositories remain verified offline only (D-046).
- Revocation of the "RepOps" app on the machine account after the run is required by the procedure; confirmation is recorded separately by the owner.
