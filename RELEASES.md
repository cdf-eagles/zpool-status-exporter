# Releases

[CHANGELOG.md](CHANGELOG.md) lists the changes, and
[GitHub releases](https://github.com/cdf-eagles/zpool-status-exporter/releases)
hold the files.

## Verify a download

`SHA256SUMS` covers every other file, and each of those has an attestation of its
build provenance:

```sh
gh attestation verify zpool-status-exporter-1.4.0.pkg \
  --repo cdf-eagles/zpool-status-exporter
```

From v1.4.0, a software bill of materials (SBOM) in CycloneDX format lists the Go
standard library and every module in each binary:
`zpool-status-exporter-<version>-<os>-<architecture>.cdx.json`. To verify it for an archive
or a package, add `--predicate-type https://cyclonedx.org/bom`.

[`packaging/packages-signing.asc`](packaging/packages-signing.asc) verifies the
signature of the RPM (Red Hat Package Manager) packages. Up to v1.5.0, use the
[earlier key](https://github.com/cdf-eagles/packages/blob/main/keys/packages-signing-old.asc).
The Debian packages are not signed themselves; the package repository signs the
index that lists them.

## Versions

| Branch prefix | Raises |
|---|---|
| `major/` | Major version |
| `feat/` | Minor version |
| `fix/` | Patch version |
| `build/`, `ignore/`, and `dependabot/` | Nothing; ships with the next release |

## Make a release

1. Run `scripts/next-version.sh`, which proposes the version from the pull
   requests merged since the last release and prints the tag commands. It needs
   the GitHub command-line tool, `gh`.
2. Push a signed `vX.Y.Z-rc.N` tag on a `main` commit. The workflow builds the
   archives, packages, and SBOMs, signs the RPM packages, tests them on AlmaLinux 9
   and 10 and the Debian packages on Debian 13 and Ubuntu 26.04, each on its own
   architecture, and publishes a pre-release.
3. Prove the release candidate, then push a signed `vX.Y.Z` tag on the same
   commit. The workflow publishes the candidate's own files after checking their
   checksums and attestations.
4. Merge the pull request the workflow opens on
   [packages](https://github.com/cdf-eagles/packages)
   (`scripts/update-package-repository.sh`). `pkg`, dnf, and apt then offer the
   upgrade.

| Name | Holds |
|---|---|
| `PACKAGES_SIGNING_KEY` (secret) | The OpenPGP key that matches `packaging/packages-signing.asc` |
| `PACKAGES_APP_CLIENT_ID` (variable) and `PACKAGES_APP_PRIVATE_KEY` (secret) | The GitHub App that opens the pull request, installed only on `packages` |
