# Local release candidate packaging

BreakGuard has no public release yet. On a Linux AMD64 host with the README toolchains installed and a clean Git commit, create a reviewable candidate archive:

```sh
bash scripts/package-local.sh 0.1.0-rc.1
sha256sum -c dist/breakguard-0.1.0-rc.1-linux-amd64.tar.gz.sha256
tar -tzf dist/breakguard-0.1.0-rc.1-linux-amd64.tar.gz
```

The archive includes compatible Go and Rust executables, the Apache-2.0 license, third-party license notices, README, and a manifest with the source commit and protocol version. The script launches both executables before packaging and uses fixed archive metadata. Repeating the script on the same source and toolchains must produce the same checksum. The runner is built and verified separately; the comparison report records its inspected image ID.

This local archive is **not** a verified cross-platform release. Linux ARM64, macOS AMD64/ARM64, and Windows AMD64 need paired builds and launch checks on matching runners. Image registry digests, SBOM, provenance, dependency/license/secret/image scan results, and an immutable public tag remain release gates. Do not call a local candidate a stable release or publish its checksum as a multi-platform release.

The [release candidate workflow](../.github/workflows/release-candidate.yml) is ready to build and launch paired binaries on five matching GitHub runners after the project has a public repository. Its artifacts are candidate archives only; no published release or image is produced. The shared [platform packager](../scripts/package-platform.py) also works locally on Linux AMD64 after both release binaries are built.

For a local runner inventory after building both documented images, run:

`python3 scripts/runner-manifest.py --version 0.1.0-rc.1 --image-312 breakguard-runner:py312 --image-313 breakguard-runner:py313 --output dist/runner-manifest.json`

The JSON ties the candidate CLI version and protocol to the inspected Python 3.12/3.13 local image IDs and source commit. Local image IDs are not registry digests; publish and verify registry digests before a stable release.

After building candidate archives from a clean commit, run `python3 scripts/release-evidence.py --version 0.1.0-rc.1 --dist dist`. This verifies archive checksums and writes `release-evidence.json` plus a deterministic SPDX dependency inventory at `sbom.spdx.json`. The inventory lists Go modules and Rust crates with unknown dependency licenses left as `NOASSERTION`; it is not a license scan or a signed provenance attestation.

With both pinned runner images already built, `bash scripts/release-dry-run.sh 0.1.0-rc.1` performs the complete local Linux AMD64 candidate build twice, checks that both archive hashes repeat, records runner identities, and writes the evidence files. It requires a clean commit and the documented Go/Rust/Python/Docker setup.

The current [release candidate review](release-review.md) records local evidence and unresolved gates.

After the local dry run, run the packaged regression fixture under both pinned Python runners with `VERSION=0.1.0-rc.1 ARCH=amd64 bash scripts/publish-runners.sh --dry-run`. This builds and tests local images without logging into a registry.

## Future hosted release

The [release workflow](../.github/workflows/release.yml) runs on a semantic version tag without a leading `v`, such as `0.1.0-rc.1`. It requires the CI, security, and five-platform candidate workflows to pass, then checks archive hashes. Before creating the release, it requires GitHub's immutable releases setting and a repository secret named `RELEASE_ADMIN_TOKEN` with repository Administration read permission to verify that setting. It creates a draft with all archives, checksums, SBOM, and evidence attached, publishes it, and verifies the resulting release attestation. [GitHub documents](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases) the immutability and attestation behavior. This workflow is prepared locally but has not run.

If a published release has a defect, publish a new fixed version and point users to the last verified version. Do not move a published tag or replace its checksum.

The hosted build records signed build provenance for each ZIP. After hosted preflight, native Linux AMD64 and ARM64 jobs build and test both Python runners with the packaged binaries. They upload the images to GHCR, pull them back by digest, and record the digest references in the release manifest. For a public release, verify that the GHCR package permits anonymous reads. Choose the manifest entry for your Python version and Docker host architecture, run `docker pull` with its `reference`, and use that same digest reference in `runner_image`.

Apache-2.0 is the project license. No project-specific attribution notice or per-file header is currently required; revisit `NOTICE` if a contributed file brings a required notice. The [local license audit](../scripts/license-audit.py) checks the project license and reviewed Go/Rust dependency license expressions, rejects unknown licenses, and includes dependency license texts in each archive. The security workflow also has a separate Trivy license gate, which still needs to run in CI.
