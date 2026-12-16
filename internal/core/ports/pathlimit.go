package ports

// WindowsPathLimit is the longest temporary copy path, in UTF-8 bytes, that
// git for Windows accepts (ADR-0006 PoC-3 outcome (c), D-034, D-035): exactly
// this many bytes work, one more does not. It is one constant shared by the
// command's preventive folder check (internal/cli) and the copier's
// per-repository pre-check (adapters/gitcopy), which cannot import each other
// (UC-05 plan §3.5 check 3, QA slice 4 opinion 5). It lives beside the copier
// port so both layers may use it; its literal is pinned by a test.
const WindowsPathLimit = 220
