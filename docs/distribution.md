# Verified distribution and recovery

Cude 0.27.0-preview.8 targets Linux and macOS on AMD64 and ARM64. The managed Hub uses Linux containers, Docker Compose v2 with `--wait`, Bash and tar. The Runner and management CLI run on the host. Keep each organization's Runner in its own `CUDE_HOME` and data directory. No command in this guide manages the projects' downstream infrastructure.

## Choose a trust source

For an official build, use a current authenticated GitHub CLI with `gh attestation verify`. Get the full commit ID from a reviewed release decision. A tag resolved through GitHub also works when you trust the repository's current tag mapping. Check the tag and commit before running downloaded code.

```bash
set -e
tag=v0.27.0-preview.8
repo=cude-ai/cude
revision=$(gh api "repos/$repo/commits/$tag" --jq .sha)
stage=$(mktemp -d)
gh release download "$tag" --repo "$repo" --pattern install.sh --dir "$stage"
gh attestation verify "$stage/install.sh" --repo "$repo" --deny-self-hosted-runners \
  --signer-workflow "$repo/.github/workflows/distribution.yml" \
  --source-ref "refs/tags/$tag" --source-digest "$revision"
bash "$stage/install.sh"
```

The installer checks the pinned digest of the manager from that tag. The legacy one-line installer shown during pairing trusts the bootstrap script from `main`. Use the verified sequence above in its place for independent provenance. On a reviewed local checkout, `bash install.sh --source .` and `cude hub install --source .` build from operator-selected code. The local path requires access to the build dependencies and deliberately skips GitHub verification.

| Asset | Purpose |
| --- | --- |
| `cude-bundle.tar.gz` | Tracked source, licenses, notices, both Dockerfiles and four native binaries with their version and hashes |
| `release.json` | Source commit, version, supported targets, binary hashes and storage format |
| `install.sh` and `manager.sh` | Bootstrap and management CLI |
| `cude-{linux,darwin}-{amd64,arm64}` | Standalone executable for the named host |
| `SHA256SUMS` | Transfer integrity for the eight other files |

`cude verify FILE --commit SHA` checks a release file against the installed manager's tag, the selected source commit and the Cude signing workflow on GitHub-hosted runners. Omitting `--commit` resolves the tag online. Compare a file's name and digest with the verified manifest before selecting a platform. Checksums obtained from the download server alone cannot establish publisher identity.

`cude hub install` verifies the archive before extraction. It selects the bundled Linux executable for the container, keeps the other targets for Runner downloads and checks all four hashes during image assembly. PostgreSQL and the CA certificate build stage still use external images. The attestation covers the release assets. Locally assembled images, third-party tools and registry availability are outside that claim.

`cude runner install --hub URL` trusts the selected Hub. It requires a matching version, a unique SHA-256 entry, matching bytes and a successful version probe. Use `--official` to verify the binary against GitHub **before execution** on every installation and update. This option also works with `cude runner update --official`. The choice persists for that installation. A local rebuild can legitimately have different bytes. Use a separate installation if you change trust sources. Never point a Runner at an untrusted Hub.

## Upgrade from 0.26.0-preview.8

1. Drain work and pause new work in every organization. Stop Runners and preserve the original management CLI, each Runner directory, Hub settings, keys and a coordinated stopped backup of both volumes. Store audit checkpoints externally. Record queue states, project revisions and machine IDs.
2. Install the verified 0.27 manager on every machine. Older managers use their previous update mechanism. Once on 0.27, `cude update --version 0.27.0-preview.8` verifies both scripts. Without a version the manager selects the first published entry returned by GitHub, including previews. It refuses a downgrade.
3. Run `cude hub update` using the existing home, project and settings. For a reviewed checkout use `cude hub update --source .` with a matching CLI. Storage stays at format 2. This transition supports the tagged 0.26 baseline and same-version rebuilds. For older states follow the [earlier upgrade steps](upgrade.md) first.
4. Check `cude hub version`, `cude hub diagnostics` and the organization-specific diagnostics. Confirm readiness, isolation, pause state, history and audit continuity. Run `cude runner update` on each stopped Runner, then check `cude runner version` and `cude runner diagnostics`. Use `cude runner start` with existing enrollment. Resume each queue only after checking its intended state.

## Recover a failed change

Each Hub build gets a distinct local image tag. Keep the current and previous image and source directory. Retain the legacy Compose image for a return to 0.26. During an update the CLI journals the last accepted source in `hub/pending`. It checks Compose health, the actual version and default-organization readiness. On failure it tries the saved image without rebuilding and returns a failed update status even if recovery succeeds. Obtain the fresh admin link with `cude hub dashboard`. Check other organizations separately.

After an interruption, inspect `cude hub status` and `cude hub version`. A stale `.changing` directory can remain after a forced termination. Remove that empty lock directory from the relevant component only after confirming that no manager or Compose operation remains. Keep writes paused and preserve the failed state. Use the 0.27 manager for these commands.

```sh
cude hub rollback
cude hub version
cude hub diagnostics
# On each stopped Runner whose binary changed
cude runner rollback
cude runner version
```

A Hub rollback recovers a pending transition or consumes one previous snapshot. A Runner rollback checks and restores the retained executable from the last change, preserving local options, credentials and data. Its checksum protects against corruption. The saved executable retains its original trust source, even if the new version enabled `--official`. Reinstall the matching saved manager last. If automatic Hub recovery succeeded, skip the manual Hub rollback to avoid selecting an earlier snapshot.

**Binary rollback leaves data in place.** It does not undo work, restore accounts or rewind the database. If the required image is unavailable, formats differ, readiness fails or histories disagree, keep the installation isolated and [restore the coordinated backup](project-history.md#restore-or-roll-back). Verify changes to membership and revocations before reconnecting.

## Release evidence

The distribution workflow builds from a clean Git snapshot, then exercises the exact packaged binaries, CLI and loopback enrollment on Ubuntu 24.04 (AMD64 and ARM64) and macOS 15 (Intel). For Apple Silicon, the [PR build](https://github.com/cude-ai/cude/actions/runs/50337880116) was downloaded, checked against the GitHub artifact digest and tested on a local macOS 15.7.7 ARM64 machine while hosted Macs were queued. Both `test-release.py` and `test-cli.py` passed with the packaged executable. The [recorded hashes](../scripts/check-apple-silicon.py) bind that result to the exact executable, installer, manager and tests. A different version or digest requires a new native macOS 26 ARM64 job. A matching digest is shown separately from a hosted native test. The Linux AMD64 Compose job starts the pinned 0.26 revision, populates two organizations, tests stopped backup and restore, upgrades, rolls back and upgrades again. It compares catalogs, scheduling, audit checkpoints, Runner bindings, records and metrics. The normal verification job separately tests a fresh source build. Pre-publication tests substitute a local download and verifier to exercise both success and refusal.

Publishing the designated GitHub prerelease triggers another build. Only after all checks pass can isolated jobs attest the files, verify the live attestations, attach the assets and compare a fresh download. These jobs run no repository code with write credentials. The signing and upload conditions select only `v0.27.0-preview.8`. Review the allowlist and compatibility baseline before the next release. Pull requests get read access only. Wait for the distribution workflow to finish before using a new release. See [GitHub attestation verification](https://cli.github.com/manual/gh_attestation_verify) for verifier requirements.
