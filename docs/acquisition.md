# Pinned acquisition and offline replay

BreakGuard can acquire target wheels from PyPI and downstream projects from GitHub. Acquisition is opt-in: set `allow_network: true` in the plan for a cache miss. Workers still run with `--network none`. `breakguard validate` never downloads anything; for remote inputs, it checks the verified local cache and reports a missing entry if one has not been acquired.

For a PyPI wheel, replace one side's local `baseline_wheel` or `candidate_wheel` with a version and the expected SHA-256 of the *specific compatible wheel*:

```yaml
baseline_pypi:
  version: "1.2.3"
  sha256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
```

The example hash is a placeholder. Obtain the real wheel digest from a trusted release listing. BreakGuard requires the PyPI metadata and downloaded bytes to match that digest, checks the wheel name, tags, contents, and size, and stores it under the digest in the user's cache. A local candidate wheel can be used on the other side to test an unpublished build. The target wheel must match `package`; an sdist is not accepted.

For a GitHub project, replace `local_path` with an `owner/repo` and its full 40-character commit SHA:

```yaml
projects:
  - name: downstream
    github_repo: owner/repo
    github_commit: 0123456789abcdef0123456789abcdef01234567
    command: [python, -m, unittest, discover, -s, tests]
```

BreakGuard confirms the commit through the GitHub API, downloads its archive over HTTPS, rejects links, unsafe paths, unsupported members, excessive size, and excessive file counts, then records the exact commit, archive digest, and extracted project digest in the report. A branch name or abbreviated SHA is rejected. For public repositories, no credential is needed. For an authenticated GitHub API request, set `GITHUB_TOKEN` in the BreakGuard process environment; it is not passed to Docker or recorded in the report.

After a successful acquisition, set `allow_network: false` and run the same plan again. BreakGuard uses verified cache entries without contacting PyPI or GitHub. On Linux the cache is normally under `~/.cache/breakguard/`; the standard user cache directory is used on other hosts. The report's input identities should match across both runs. Cache corruption is an error, not a reason to trust different bytes.

## Reproducible public project check

After the [README quickstart](../README.md) builds `bin/breakguard`, `bin/breakguard-engine`, the fixture wheels, and `breakguard-runner:dev`, run:

```sh
python3 tests/public_github_integration.py
```

The script verifies and downloads a small pinned `peppercorn` wheel needed by `pypa/sampleproject`, compares the checked-in demo wheels against the public project at an exact commit, then repeats the comparison offline. Both runs must execute the real project test command and report identical input identities. The demo package is unrelated to sampleproject, so this is an acquisition and execution smoke test rather than evidence of useful downstream coverage.

The [GitHub Actions example](../.github/workflows/example-compare.yml) builds BreakGuard from the triggering commit and the runner from a digest-pinned Python base. It uploads JSON evidence before applying BreakGuard's exit code to the job. Copy and adapt its plan and build steps for a downstream project that actually depends on your target package.
