# Contributing

BreakGuard is a pre-release project. Please keep changes small, add a real fixture or focused test for behavior changes, and run the commands in the README. The OpenSpec change `build-downstream-regression-cli` describes the current implementation plan; propose design changes before altering the protocol or security boundary. CI runs Go unit/race/vet, Rust test/fmt/clippy, schema checks, and Docker integration tests. On a Linux Docker host, use the README verification commands before proposing a change.

Report vulnerabilities privately rather than opening a public issue. See [SECURITY.md](SECURITY.md). Do not include secrets or private downstream repositories in bug reports.
