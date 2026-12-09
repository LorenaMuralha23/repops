# QA Validation: UC-04 Slice 1 (HTTP/1.1-only transport, D-4)

> **Status:** QA validation, 2026-12-09. Issue [#13](https://github.com/LorenaMuralha23/repops/issues/13).
> **Under test:** uncommitted working tree on branch `feat/13-slice1-transport`: new `internal/adapters/github/transport.go` and `transport_test.go`; changed `client.go` (`newClient` uses `newTransport()`, one comment).
> **Checked against:** [UC-04 plan](../architecture/plans/uc-04-implementation-plan.md) §5, §9 (slice 1 row), §9.1, D-4, QA-P4-5/P4-10/P4-11; [UC-04 spec](../specs/uc-04-change-visibility.md) AC-17; [UC-06 plan](../architecture/plans/uc-06-implementation-plan.md) D-10; [UC-06 slice 6 validation](validation-uc-06-slice-6.md) §10.
> **Environment:** Windows 11, go1.27.4 windows/amd64, no C compiler (no `-race`), no WSL, no Docker. Mutants and probes ran in a scratch copy of the module outside the repository; the repository was not modified by QA. No GitHub call, no real credential.

## Verdict

**APPROVE.** No blocking finding. Three non-blocking findings (QA-U1-1 to QA-U1-3) and a carry-forward list (section 7).

The transport cannot re-send a request: every protection is exercised by a test that fails when it is removed, and an independent control (a raw HTTP/2 server that answers GOAWAY) shows the default Go transport re-sending the same requests many times while the new transport sends exactly one.

## 1. Commands and results

| Command | Result |
|---|---|
| `go test -count=1 ./...` | all packages `ok` (cli 48.7 s, github 2.0 s) |
| `go vet ./...` with `GOOS=windows`, `linux`, `darwin` | clean (Linux and macOS compiled and vetted, not executed) |
| `gofmt -l .` | empty |
| `git diff --stat go.mod go.sum` | empty (no new dependency; imports of the new files are `crypto/tls`, `net/http`, stdlib test packages and the module's own `ports`) |
| `go test -count=1 -v -run 'Transport\|NewUses' ./internal/adapters/github` | 1 control + 4 groups x 5 methods + structural test, all PASS |
| Non-ASCII scan of `transport.go`, `transport_test.go`, `client.go` diff | one match: a `§` in the `transport.go` comment (a section sign, not a hidden or bidi character); nothing else |
| Secret / personal path scan (`mural`, `C:\Users`, `ghp_`, `gho_`, `token=`) | only the module import path (`github.com/<owner>/repops/...`, already used across the repository); no local path, no token; the tests use the literal `"tok"` |

## 2. Can the transport re-send a request? (reading net/http, go1.27.4)

- Retry on a reused connection is `persistConn.shouldRetryRequest`: it returns false immediately when `!pc.isReused()` ("a fresh connection"). With `DisableKeepAlives = true` no connection is ever reused, so the `nothingWrittenError` path (retry if no body or `GetBody != nil`) and the idempotent replay path (`isReplayable`: GET/HEAD/OPTIONS/TRACE, or an `Idempotency-Key` header) are unreachable. The only other `true` is `http2isNoCachedConnError`, an HTTP/2 path.
- HTTP/2 replay (GOAWAY, unprocessed stream) is inside the h2 transport; it is not reachable when h2 is not negotiated (section 3 proves this on the wire).
- `isReplayable` does not list PATCH or DELETE; the replay of those methods seen in UC-06 slice 4 is the h2 transport's own rule (a request with no body, or with `GetBody`, is retried on a new connection after GOAWAY). My control reproduces it (section 3).
- Bodies: all three production requests use `strings.NewReader` or `bytes.NewReader` with `http.NewRequestWithContext`, so `GetBody` is set. That is harmless with HTTP/1.1 and no reuse, but it is the second replay path D-4 mentions; the non-rewindable `PATCH` body is slice 2 (carry-forward C3). A `PATCH` with a body and `GetBody == nil` was not resent even by the default transport in my control (1 request), which confirms the "one line" hardening is real and needed only for `GetBody`-bearing bodies.
- Proxy: `Clone()` of `http.DefaultTransport` keeps `Proxy: ProxyFromEnvironment`. Run with `HTTPS_PROXY=http://127.0.0.1:3128 NO_PROXY=example.org`, `api.github.com` and `github.com` resolve to the proxy for both the default clone and `newTransport()` (identical); with `NO_PROXY=github.com` both return no proxy (identical). A CONNECT through a local counting proxy to the h2 stub: CONNECT sent as `HTTP/1.1` for both; the default clone then negotiated `h2`, `newTransport()` sent ProtoMajor 1 with empty ALPN. So h2-through-proxy is covered by my probe, not by a repository test (QA-U1-2).
- Redirects: `CheckRedirect` returns `ErrUseLastResponse` in `client.go`, unchanged by the diff; the existing redirect tests pass.
- Timeouts and dial settings: kept by `Clone()` (not changed).

## 3. Independent scenarios (scratch, not versioned)

**3.1 GOAWAY control.** A raw TLS server offering `h2` and `http/1.1` counts every request; on an h2 HEADERS frame it replies GOAWAY (last stream 0, NO_ERROR) and closes. Counts of requests the server saw, per method, default clone versus `newTransport()`:

| Request | Default clone (h2) | `newTransport()` |
|---|---|---|
| GET, no body | 14 | 1 (HTTP/1.1) |
| DELETE, no body | 27 | 1 |
| PATCH, no body | 14 | 1 |
| POST with `GetBody` | 2 | 1 |
| PATCH with body and `GetBody` | 2 | 1 |
| PATCH with body, `GetBody == nil` | 1 | 1 |

This reproduces the UC-06 slice 4 finding on the default clone (including DELETE and PATCH) and is the control the repository tests lack for the GOAWAY mode (QA-U1-1).

**3.2 Hijack-drop on the httptest h2 stub, all methods.** GET, POST, PATCH, DELETE, PUT, with and without a body: both the default clone and `newTransport()` saw 1 request (the h2 stream-abort error is not retried). So the repository drop test, which uses the same mechanism, proves "exactly one" for HTTP/1.1 but cannot distinguish the default transport; the negative control proves the stub offers h2 (QA-U1-1).

**3.3 Warm connection then drop (POST).** Default: 1 connection, error `stream error ... INTERNAL_ERROR`; new: 2 connections, `EOF`, no resend.

## 4. Do the tests prove it? Mutants (scratch copy, `go test -count=1` in the package)

| # | Mutant | Result | Killed by |
|---|---|---|---|
| M1 | `DisableKeepAlives = false` | killed | `TestTransportDoesNotReuseConnections` (all 5) |
| M2 | `Protocols` lines removed | killed | `TestNewUsesTheRestrictedTransport` |
| M2b | `Protocols` HTTP/1 and HTTP/2 | killed | `TestTransportIsHTTP1Only` |
| M3 | `ForceAttemptHTTP2 = true` | killed | structural test |
| M4 | `TLSNextProto = nil` | killed | structural test |
| M5 | `NextProtos` removed | killed | structural test |
| M5b | `NextProtos = ["h2","http/1.1"]` | killed | `TestTransportIsHTTP1Only` |
| M6 | `MinVersion` removed | killed | structural test only (see QA-U1-3) |
| M10 | `MinVersion = TLS10` | killed | structural test |
| M9 | `TLSClientConfig = nil` | killed | `trust` helper `t.Fatal` and `TestTransportIsHTTP1Only` |
| M11 | `newClient` uses a default clone instead of `newTransport()` | killed | `TestTransportIsHTTP1Only` (all methods); `TestTransportDoesNotReuseConnections` |
| M12 | only `Protocols` kept (everything else removed, plain TLS config) | killed | `TestTransportDoesNotReuseConnections` and the structural test (behavior alone: HTTP/1.1 is sent, so the h1 test passes; reuse and the structural test catch it) |
| M13 | only `TLSNextProto` kept | killed | `TestTransportIsHTTP1Only` and the structural test |
| M14 | only `NextProtos` kept | killed | `TestTransportDoesNotReuseConnections` and the structural test |
| M15 | keep-alive off only, all h2 settings removed | killed | `TestTransportIsHTTP1Only` |
| M16 | everything except keep-alive-off kept | killed | reuse test |

Survived: none. Two early mutants (M2 as `Protocols = nil`, M7) were invalid (nil dereference, unused import) and were redone as M2, M12..M16; they are not counted.

Notes: (a) the drop test (`...SendsExactlyOneRequest`) was not the killer for any mutant, because on a fresh HTTP/1.1 connection a drop is never retried by Go; it is a regression test for "a retry loop is added later", not for the current settings. (b) The negative control passes and shows `h2` for the default clone, as P4-10 requires. (c) `TestTransportDoesNotReuseConnections` counts `StateNew`, so a transport that reuses a connection fails with 1 connection (M1 killed). (d) The allowlist tests are untouched (`client_test.go` has no diff); four entries and DELETE refused still pass.

## 5. The DEV's deviation: `MinVersion: tls.VersionTLS12`

Not in the plan. Judgment: **acceptable, non-blocking.** Go's client default minimum is TLS 1.2 already (so no behavior change), and `Clone()` of the default transport has a nil `TLSClientConfig`, so replacing it loses nothing. Setting it explicitly documents the floor and survives a future change of Go's default or GODEBUG. Costs: one more line to justify, and the structural test treats an unset `MinVersion` (0) as "below TLS 1.2" though it is behaviorally equal (M6 killed on a behavior-equivalent change). It should be recorded in the PR description as a deviation and a one-line comment added saying "explicit floor, same as Go's default". The plan §5 text should list it (PO/owner decision, not QA).

The comment change in `client.go` ("redirects are never followed, and the transport never re-sends a request (HTTP/1.1 only, no connection reuse; see newTransport)") is accurate for this slice. The `transport.go` comment says "a new HTTP/1.1 connection per request"; accurate. The older comment at `client.go:81` about redirects is unchanged and still true.

## 6. Findings

**QA-U1-1 (non-blocking): no repository test reproduces a resend on the default transport.** The negative control proves only that h2 is negotiated, not that the default clone re-sends; the drop test passes for the default clone too (3.2). Proposal: add a GOAWAY stub (the raw server in 3.1 is about 50 lines of std library code) in slice 2 or later, so the "exactly one" assertion has a control that sees more than one. This does not block slice 1 because the settings are individually pinned by the structural test and the behavior tests, and my scratch control shows the effect.

**QA-U1-2 (non-blocking): no repository test for proxy and CONNECT.** Behavior was verified by QA's probe (section 2), not by a test. Proposal: a test that `newTransport().Proxy` matches the default clone for a request when `HTTPS_PROXY` is set via `t.Setenv` is not reliable (the environment is read once per process); a subprocess or a stub CONNECT proxy as in the probe would be needed. Low value for the cost; record as a limitation, or take it in the slice 6 hardening if the owner wants it.

**QA-U1-3 (non-blocking): `MinVersion` deviation and the structural assertion.** See section 5. Request: record the deviation in the PR text; optionally relax the assertion to `tr.TLSClientConfig.MinVersion != 0 && < TLS12` or keep it (it is stricter than needed, not wrong).

**QA-U1-4 (non-blocking, informational): the gateway tests cover five methods, as planned.** `slice1Methods()` is hard-coded to five; nothing fails if slice 2 adds the repository `GET` and `PATCH` and forgets to extend the list. Carry-forward C1.

## 7. Carry-forward (what slices 2..6 and the live run must re-verify)

- **C1 (slice 2).** `slice1Methods()` must become seven (adds repository `GET` and `PATCH`); the four tests (HTTP/1 only, exactly one request after a drop, no reuse, no idempotency header) must run for both new methods against the production constructor, with the same `drop` stub. Consider a guard that counts the public gateway methods so a future method cannot skip the list.
- **C2 (slice 2).** The hijack-drop path for `PATCH`: the adapter returns a `*NetworkError` whose `NotSent` is false after the request was written, the stub sees exactly one `PATCH`, and no later call is made for that repository. Include a DELETE-like method in the allowlist negative test (refused before a connection), and the GOAWAY control (QA-U1-1) for `PATCH`.
- **C3 (slice 2).** The non-rewindable `PATCH` body (`GetBody == nil`, not `strings.NewReader`/`bytes.NewReader` through `NewRequest`) and its test; today all three request builders set `GetBody` implicitly.
- **C4 (slice 2).** The allowlist pattern field (`/repos/{owner}/{repo}`, GET and PATCH only, host, query, fragment, userinfo, `RawPath`, `.`/`..`) and the four exact entries: allowlist tests were unchanged in slice 1 and must still pass.
- **C5 (slice 2 or later).** An h2 stub through the production constructor stays in place for every new gateway method (the AC-17 test must be extended, not copied).
- **C6 (live run L1).** Real GitHub negotiates HTTP/1.1 (no `h2`) with the production client: confirm by observation (for example the response protocol `HTTP/1.1` through a debug-free check the owner's procedure allows) and that nothing in the real run depended on connection reuse (latency of listing pages with one handshake each; plan §5 cost hypothesis).
- **C7 (live run, owner machine).** Behavior under a real corporate proxy and `HTTPS_PROXY`, if applicable; not testable here.
- **C8 (slice 6).** Whole-suite regression: UC-01, UC-02, UC-03 adapter tests pass unchanged (they did here); the `-race` run and Linux/macOS execution remain unverified in this environment.

## 8. Limitations

No `-race` (no C compiler). Linux and macOS only compiled and vetted. No real GitHub: the real server's negotiation (ALPN, GOAWAY behavior) was not observed. Scratch tests and the scratch module copy are in the session scratchpad and not versioned. The GOAWAY control is a hand-written minimal h2 server (preface, SETTINGS, GOAWAY), not a conformant implementation; it is enough to trigger Go's unprocessed-stream replay as shown by the default clone's counts, but it is not a general h2 test.
