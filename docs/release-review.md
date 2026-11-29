# Release candidate review

Status: **not approved for a stable release**. This is a local review record, not a signed release approval.

## Verified locally

- A clean clone passed Go unit/race/vet, Rust test/fmt/clippy, protocol schema checks, and every documented Docker integration test, including the pinned public GitHub project and offline replay.
- The Linux AMD64 candidate archive contains the paired CLI and engine, README, Apache-2.0 license, and protocol manifest. Both packaged executables launch. Two builds from the same source and toolchains produced the same SHA-256. The shared ZIP packager also produced the same Linux AMD64 checksum on repeated runs.
- Docker fixtures covered candidate-only regression, clean outcome, JUnit evidence, flakiness, timeouts, interruption, output limits, and worker cleanup. The security guide documents the Docker daemon and host kernel trust boundary.
- The CLI rejects a Python 3.12/3.13 runner mismatch before project execution. Reports include the inspected runner image ID and input digests.
- A local runner manifest records the candidate CLI version, protocol, source commit, and inspected image IDs for Python 3.12 and 3.13.
- The local candidate can generate an SPDX source-dependency inventory and a toolchain/checksum evidence record. Neither is a signed provenance attestation.
- The local license audit reviewed 23 Go/Rust dependencies, rejected a restricted-license fixture, and generated identical third-party license texts in both Linux AMD64 candidate archives. Both archives contain Apache-2.0 LICENSE, README, and paired executables.
- The packaged Linux AMD64 CLI and engine detected the expected candidate-only regression with both previously cached Python runners. The current release workflow adds native runner builds, digest verification, and per-archive build attestations.
- GitHub Actions CI passed for `fbf7e06`. The security workflow passed its source dependency, license, secret, and seeded detection checks. [CI run](https://github.com/ReverseNeuron/breakguard/actions/runs/46222639515) · [Security run](https://github.com/ReverseNeuron/breakguard/actions/runs/46222639539)

## Release blockers

- The hosted scan failed for both runner images at `fbf7e06`. The updated images must be rebuilt and rescanned on GitHub. Review the uploaded findings before signing off on a release.
- A candidate workflow and deterministic packager are prepared for five runners. Linux ARM64, macOS AMD64/ARM64, and Windows AMD64 paired archives have not been built and launched on matching hosts.
- GHCR publication, immutable tag controls, release artifact upload, and hosted provenance verification remain unverified. Docker Hub returned HTTP 403 in this checkout when pulling the pinned Python base by digest. Both bases built successfully in the hosted security run at `fbf7e06`.
- No stable-version rollback procedure has been exercised, because no version has been published.

Before stable release, clear every blocker and rerun the full matrix from the candidate commit. Keep the checksums and resulting reports with the release record. Do not archive the OpenSpec change until its remaining tasks pass their acceptance criteria.
