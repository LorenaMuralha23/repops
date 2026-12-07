# UC-01 AC-32a — Live Connect/Logout on the Machine Account

- **Date:** 2026-12-06
- **Executed by:** owner (manual run), procedure prepared by DEV and reviewed by QA (QA-V23)
- **Build:** commit `400c030` (branch `feat/9-slice4-login`), Windows, Go 1.27.4, `GOTOOLCHAIN=local`, proxy variables unset
- **Account:** machine account `yeahOkLu23` only (D-026); browser in a separate/incognito profile verified before entering any code
- **Status:** Validated (live) — with the limitation noted below

## Results

| Step | Expected | Observed | Result |
|---|---|---|---|
| Keychain before | no `repops` entry | none | Pass |
| `login`, Ctrl+C while waiting (QA-V06 manual) | permission notice before the code; "Interrupted. Nothing was saved." | notice shown before URL and code; "repops login: Interrupted. Nothing was saved." | Pass (see limitation) |
| Keychain after interrupt | no entry | none | Pass |
| `login`, authorized in the browser | notice before code; "Connected to GitHub as yeahOkLu23."; exit 0 | as expected; exit `0` | Pass |
| Keychain after connect | single entry `repops:github.com` | `LegacyGeneric:target=repops:github.com` | Pass |
| `login` again | "Already connected to GitHub as yeahOkLu23." | as expected, with the hint to run `repops logout` first | Pass |
| `logout` | "Logged out" + revocation notice | "Logged out: the GitHub credential was removed from this computer." + token-validity notice with the settings link | Pass |
| Keychain after logout | no entry | none | Pass |
| Token leak scan of captured output (`gh[opsur]_`, `github_pat_`, `Bearer`) | no match | no match | Pass |
| Temporary folder removed | removed | removed | Pass |

## Limitation

- The exit code after the manual Ctrl+C was **not observed**: in PowerShell, Ctrl+C also aborts the rest of the command line, so `$LASTEXITCODE` was not printed. Exit code `1` on interruption (D-039) remains covered by the automated tests (QA slice-4 report), not by this live run.
- Device codes shown during the run were single-use and expired; they are intentionally not recorded here.
- Revocation of the "RepOps" app on the machine account after the run is required by the procedure; its completion is confirmed separately by the owner.
