# Release candidate review

Status: the **technical review for `0.1.0-rc.1` passed**. GitHub signed the candidate checklist and runner manifest with the review workflow identity, and the verification step accepted both attestations. A stable release requires a separate maintainer decision. [Attestation verification](https://github.com/ReverseNeuron/breakguard/actions/runs/46270451326/job/141369963637)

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
- The candidate jobs at `a848a4a` built both executables, checked their versions and protocol, and produced byte-identical ZIPs on repeated packaging across Linux AMD64/ARM64, macOS AMD64/ARM64, and Windows AMD64. [Candidate run](https://github.com/ReverseNeuron/breakguard/actions/runs/46267732171)
- The same run verified all five archive checksums and uploaded the candidate bundle with its SBOM and checksum evidence. The local Linux AMD64 dry run also reproduced both the tar and ZIP checksums. Tag publication and signed provenance still require an approved release run. [Hosted verification](https://github.com/ReverseNeuron/breakguard/actions/runs/46267732171/job/141362254005)
- The native runner dry run rebuilt Python 3.12 and 3.13 images from the pinned bases on Linux AMD64 and ARM64. It checked the packaged CLI and engine against each image. All four combinations rejected a Python version mismatch and classified the fixture as a candidate-only regression. [Native runner check](https://github.com/ReverseNeuron/breakguard/actions/runs/46268202275)
- The Ubuntu candidate passed the same real comparisons on both Linux architectures for Python 3.12 and 3.13. Its four image scans found no HIGH or CRITICAL OS findings. The only raw finding was a setuptools build dependency listed in pip's SBOM. The runtime check verified that only setuptools 84.2.1 was installed, that setuptools was not vendored in pip, and that 70.3.0 appeared only in the build metadata. The workflow keeps the raw reports. [Ubuntu runner evaluation](https://github.com/ReverseNeuron/breakguard/actions/runs/46269776162)
- The four runner images for `0.1.0-rc.1` passed fixtures and image scans before publication. Hosted jobs pulled each image by digest and verified its local image ID. An unauthenticated registry check resolved each digest successfully. [Candidate registry publication](https://github.com/ReverseNeuron/breakguard/actions/runs/46270282109) · [Runner manifest](releases/0.1.0-rc.1-runner-manifest.json)

## Stable release follow-up

- The earlier Debian candidates failed the security gate. Trixie reported 53 OS findings per image without an available fix. Bookworm reported two CRITICAL OS findings without an available fix on each image. Those bases were replaced in the candidate by the Ubuntu images verified above. [Trixie reports](https://github.com/ReverseNeuron/breakguard/actions/runs/46267453916) · [Bookworm reports](https://github.com/ReverseNeuron/breakguard/actions/runs/46268771129)
- The immutable GitHub Releases workflow and stable release approval remain separate from the candidate registry publication. The candidate review documents how to withdraw the first candidate and restore the previous CI configuration. [Signed technical checklist](releases/0.1.0-rc.1-review.md)

## Sign-off checklist

- [x] Build and launch the paired CLI and engine on all five supported host targets.
- [x] Verify archive checksums, the protocol version, and the source commit in the candidate evidence.
- [x] Review the Docker trust boundary and confirm that fixtures exercise resource limits, cancellation, and cleanup.
- [x] Verify Python mismatch rejection and the packaged regression fixture on both native Linux architectures.
- [x] Verify the published runner manifest against registry digests for both Python versions and Linux architectures.
- [x] Resolve release-blocking security findings and run the security workflow again against the candidate.
- [x] Review the candidate withdrawal instructions and record the source commit and evidence links.
- [x] Verify the workflow signatures for the technical checklist and runner manifest.

Before a stable release, rerun the full matrix from the stable release commit. Keep the checksums and reports with the release record.
