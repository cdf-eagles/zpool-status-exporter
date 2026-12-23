# Changelog

- 2026-12-22
  - The exporter runs `zpool`, `zfs`, `smartctl`, and its other programs from fixed absolute paths for FreeBSD and for Linux instead of searching `PATH`, and logs a warning for a `--path.*` flag that is not absolute. A host that keeps a program elsewhere must now set its flag. Found internally from backlog item 832.
  - The Linux collectors are tested against output captured from OpenZFS 2.4.1 on Ubuntu 26.04 in place of data written by hand; only the `lsblk` data for SATA disks is still synthesized. Found internally from backlog item 821.
  - On FreeBSD, `service zpool_status_exporter restart` and `stop` work after `zpool_status_exporter_smart` or `zpool_status_exporter_user` changes. The rc script of 1.3.0 sent the stop signal as the new user, which cannot stop an exporter that root started, so an upgrade or a restart with the SMART collector turned off left the old process running as root. Found internally from backlog item 821.
  - The FreeBSD package test in continuous integration (CI) restarts the exporter in both directions between root and the `zpool_status_exporter` user, and from a process started the way releases before 1.3.0 did. Found internally from backlog item 821.
  - The FreeBSD smoke test jobs in continuous integration (CI) are named for the oldest and the newest supported release instead of 15.1 and 15.2, so they can be required checks on `main` and a FreeBSD release change does not rename them. Found internally from backlog item 821.
  - `examples/alerts.yml` gains six rules: `ZfsPoolNeedsAttention` (zpool status prints a message for an ONLINE pool), `SmartDeviceUnreadable`, `SmartDeviceVanished` (a disk's serial number is gone while the SMART collector works), `SmartTemperatureHigh`, `NvmeSpareLow`, and `NvmeWearHigh`, the last two for NVM Express (NVMe) disks. No rule used those series before. Found internally from backlog item 825.
  - The example alert `SmartErrorLogGrowing` uses `delta()` in place of `increase()`, because the error log count is a gauge: `increase()` took a disk swapped for one with fewer log entries for a counter reset and fired. Found internally from backlog item 825.
  - Continuous integration (CI) checks `examples/alerts.yml` with promtool 3.17.0 and runs its unit tests, `examples/alerts_test.yml`. Found internally from backlog item 825.
  - The exporter exports `process_cpu_seconds_total`, `process_resident_memory_bytes`, and `process_start_time_seconds` on FreeBSD, read with getrusage(2) and the `kern.proc.pid` sysctl. The Prometheus client library's process collector reads the Linux process file system (procfs), so it exported nothing there; Linux keeps that collector. Found internally from backlog item 824.
  - The SMART collector scans for devices again on the first run after a disk is added, removed, or replaced, so a hot-swapped disk exports SMART data within one collection interval (10 minutes by default) instead of up to six hours later, and a removed disk's series end as soon. A change is a different disk name or serial number in the operating system's inventory; ZFS volumes and a failed inventory read do not count. Found internally from backlog item 823.
  - Added `zfs_exporter_collector_failures_total` and `zfs_exporter_collector_runs_total`, which count each collector's failed runs and all its runs since the exporter started. `zfs_exporter_collector_up` shows only the last run, so a failure between two scrapes was never recorded. Found internally from backlog item 822.
  - `examples/alerts.yml` gains `ZfsExporterCollectorFlapping`, a warning when more than a quarter of a collector's runs fail for an hour. A collector that fails every other run fired no rule before, because each failing rule needs an unbroken failure. Found internally from backlog item 822.
  - The Linux smoke test in continuous integration (CI) no longer fails at random with "Permission denied the ZFS utilities must be run as root.": it applies the OpenZFS package's device rule to `/dev/zfs` after loading the module, because systemd-udevd can load the module's device before it reads a rule installed a moment earlier. Found internally from backlog item 821.
  - The release builds nfpm, now 2.49.2 in place of 2.49.0, from the continuous integration (CI) tool module `ci/tools/go.mod`, before the package signing key is written, instead of fetching a version named in the workflow while the key is on disk. Dependabot updates it there, and CI scans it with govulncheck. Found internally from backlog item 833.
  - CI checks the licenses of the modules that its Go tools (govulncheck, go-licenses, and nfpm) link against `ci/allowed-licenses` plus the Mozilla Public License 2.0 (MPL-2.0); the list for the exporter itself is unchanged. Found internally from backlog item 833.
  - Every release job has a time limit, and no release checkout leaves the job's token in the clone. Found internally from backlog item 834.
  - CI pins the Snyk command-line tool 1.1310.0 (by version and checksum) in place of 1.1309.1. Found internally from backlog item 839.
  - The packages create a `zpool_status_exporter` user and group, and the exporter can run as that user when the SMART collector is off. On FreeBSD, `sysrc zpool_status_exporter_smart=NO` turns the collector off and makes that user the default; the rc script could not start the exporter as any user but root before, because it wrote the pidfiles in `/var/run`, and they are now in `/var/run/zpool_status_exporter/`. On Linux, the new `zpool-status-exporter-unprivileged` unit does the same and conflicts with `zpool-status-exporter`. With the SMART collector on, the exporter still runs as root. Found internally from backlog item 821.
  - The FreeBSD package asks for user and group number 710, which the ports tree's `UIDs` and `GIDs` files list as free, and takes the next free number where 710 is in use; the RPM package declares the account in a `sysusers.d` file and leaves the number to the system.
  - Continuous integration (CI) runs the smoke test a second time as the `zpool_status_exporter` user on FreeBSD and Linux, and on FreeBSD builds the package, installs it, and starts the exporter through its rc script with the SMART collector off and on (`packaging/test/check-freebsd-pkg.sh`). Found internally from backlog item 821.
  - Continuous integration (CI) runs the built exporter against a real ZFS pool: `scripts/smoke-test.sh` creates a file-backed mirror, starts the exporter, and checks that every collector except smart succeeds and that the metrics describe the pool. Jobs run it in FreeBSD 15.1 and 15.2 virtual machines (vmactions/freebsd-vm v1.6.1, the first release with 15.2) and on an Ubuntu 26.04 runner with the distribution's OpenZFS package, the first run of the Linux collectors against real output. Found internally from backlog item 821.
  - `.github/actionlint.yaml` declares the `ubuntu-26.04` runner label, which actionlint v1.7.12 does not know yet.
  - `examples/alerts.yml` gains `ZfsPoolCollectorFailing`, a critical alert for a failing pool collector: a failed run exports no pool or vdev series, so `ZfsPoolNotOnline` and the other pool and vdev rules cannot fire while it lasts. `ZfsExporterCollectorFailing` now covers the other collectors. Found internally from backlog item 821.
- 2026-12-17
  - A final release's pull request on the package repository, `packages`, also adds the FreeBSD package (`zpool-status-exporter-<version>.pkg`), which `packages` now serves from a signed FreeBSD pkg repository, so `pkg install zpool-status-exporter` works and `pkg upgrade` offers each new release; the README's Install section gives the setup. Found internally from backlog item 782.
- 2026-12-12
  - The exporter is built and tested with Go 1.27.5 (`go.mod`, the CI tool module, and the golangci-lint hook) in place of 1.27.4, whose standard library has four vulnerabilities fixed in 1.27.5, in `net/http` (among them GO-2026-7051 and GO-2026-7049) and `encoding/json` (GO-2026-7038); the exporter serves its metrics over `net/http`. Found internally from backlog item 746.
- 2026-12-06
  - CI steps that test a value hand it to `grep` as a here-string, or capture a command's output first, instead of piping it into `grep -q`: under `pipefail` an early-exiting `grep` can fail the writer and so the step (shellcheck SC2337, reported once Homebrew's shellcheck was upgraded).
  - Continuous integration (CI) pins nfpm 2.49.0 in place of 2.48.0 and the Snyk command-line tool 1.1309.1 (by version and checksum) in place of 1.1308.4, the newest releases the CI runners can install. Found internally from backlog item 637.
- 2026-12-05
  - Every release binary is built from a clean tree: the Linux binary of v1.2.1-rc.1 carried a `+dirty` version stamp because the release wrote the FreeBSD binary into the untracked `build/` first. `build/` is now ignored, and the release fails when a binary's build information does not show `vcs.modified=false`.
  - The release publishes each binary in an archive, `zpool-status-exporter-<version>-<os>-amd64.tar.gz`, with the manual page and the license texts it must carry: the repository's `LICENSE`, the Go standard library's, and the `LICENSE` and `NOTICE` files of every module it links, under `third_party/`. The bare `zpool-status-exporter-<os>-amd64` release files are gone. The RPM package installs the same texts in `/usr/share/licenses/zpool-status-exporter/`, and the FreeBSD package in `/usr/local/share/licenses/zpool-status-exporter-<version>/`; before, the packages and binaries carried none of them, which the Apache 2.0, MIT, and BSD licenses of the linked modules require. The release build collects the texts with go-licenses v2.0.1, pinned in `ci/tools/go.mod`, and the RPM check on AlmaLinux 9 and 10 confirms they are installed. Found internally from backlog item 713.
  - Continuous integration (CI) fails when a module linked into the FreeBSD or Linux build carries a license not on `ci/allowed-licenses` (BSD 2-Clause, BSD 3-Clause, MIT, ISC, and Apache 2.0), and govulncheck also scans the go-licenses binary built from the CI tool module. Found internally from backlog item 713.
  - The README's Licenses section names the repository's license and the licenses of the Go modules statically linked into the release binaries and packages. Found internally from backlog item 712.
- 2026-11-23
  - Continuous integration (CI) retries each pinned tool download (`--retry 8 --retry-delay 30 --retry-max-time 300 --retry-all-errors`) for up to about five minutes, so a passing error from GitHub's release download service, such as the 504 replies of 2026-11-08, no longer fails the job before its checks run; the SHA-256 check after each download is unchanged. Found internally from backlog item 516.
- 2026-11-22
  - dnf installs the exporter from the account's package repository (https://cdf-eagles.github.io/packages/) and offers each new release as an upgrade. A final release opens a pull request on cdf-eagles/packages that lists its RPM (Red Hat Package Manager) package (`scripts/update-package-repository.sh`), signed in as a GitHub App installed only on that repository. Found internally from backlog item 632.
  - The release signs the RPM package with the package repository's OpenPGP key (`PACKAGES_SIGNING_KEY`, public key `packaging/packages-signing.asc`) and checks its signature, installation, and removal on AlmaLinux 9 and 10 before publishing the release candidate.
  - Continuous integration (CI) installs Python 3.13.18 with `actions/setup-python` (`PYTHON_VERSION` in the workflow's `env:` block) in every job that runs Python, instead of using the runner image's own `python3`, whose version changed with the image. The weekly Tool drift job checks the pin against its line's latest patch release. Found internally from backlog item 536.
- 2026-11-18
  - The Snyk job also tests the Python tools pinned in `ci/requirements.txt`, which Snyk's repository import skips, and fails on any high or critical issue there. Found internally from backlog item 572.
- 2026-11-17
  - The collectors use less processor time and memory for the same metrics: over the captured FreeBSD output, one run of every collector takes about 66 percent less time and allocates about 31 percent less memory. The `sysctl` kernel statistic lines are parsed without regular expressions, the descriptors of the kernel statistic and NVM Express (NVMe) metric families are built once instead of on every collection, and `zfs get` and `zpool list` output is read into fixed fields instead of maps.
  - A line of command output longer than 64 kibibytes (1 mebibyte for `sysctl` and `zfs get`) is now parsed instead of ending that collector's parse early. A malformed `zpool list` property that the exporter does not read no longer fails the pool collector.
  - Added benchmarks for each collector, a scrape, and the parsers, and fuzz tests that hold the new `sysctl` line parsers to the regular expressions they replaced. The README describes how to compare a change with benchstat.

- 2026-11-15
  - SonarCloud analyses the exporter from continuous integration (CI) instead of its automatic analysis, so the analysis now carries test coverage and the quality gate's coverage condition on new code applies. The new `SonarCloud` job runs pysonar, pinned in `ci/requirements.txt`, reading its token from Amazon Web Services (AWS) Systems Manager Parameter Store through OpenID Connect (OIDC). Found internally from backlog item 582.

- 2026-11-14
  - Raised the indirect dependency github.com/klauspost/compress from v1.20.1 to v1.20.4, past CVE-2026-116591, two integer overflows in its `huff0` and `fse` packages fixed in v1.20.2. The module is in the module graph only through the tests of prometheus/client_golang; none of its packages is linked into the exporter, and builds for FreeBSD and Linux are byte-identical before and after. Found internally from backlog item 579.

- 2026-11-13
  - The weekly Tool drift job calls the Tool drift workflow v1.1.1, which also checks the `SNYK_VERSION` pin against the latest Snyk CLI release and opens an issue when it falls behind. Found internally from backlog item 546.

- 2026-11-12
  - Updated the indirect dependencies golang.org/x/net to v0.62.0 and golang.org/x/crypto to v0.59.0 (with x/sync v0.25.0, x/sys v0.50.0, and x/text v0.44.0). The release binary links the code of three advisories that govulncheck reports in binary mode: GO-2026-6866 and GO-2026-6860 in `golang.org/x/net/html`, and GO-2026-5932 in `golang.org/x/crypto/openpgp`. The source scan finds none of them called by the exporter; the binary now scans clean in both modes. Found internally from backlog item 547.
  - Raised the required Go version to 1.27.4, which fixes GO-2026-6859 (CVE-2026-97054), a crash of HTTP/1 servers in the standard library `net/http` package; govulncheck reports the affected code as reachable from the exporter's metrics server. Found internally from backlog item 547.
  - A Snyk job in continuous integration (CI) tests the exporter's Go module dependencies on every pull request, every push of `main`, and the weekly run, and fails on any high or critical issue, a scan error, or a missing `SNYK_TOKEN` secret. The Snyk CLI 1.1308.4 is downloaded from its GitHub release and verified by its checksum. Found internally.
  - The README shows status badges for the CI workflow on `main`, the Release workflow, and CodeQL code scanning.

- 2026-11-09
  - The weekly Tool drift job calls the Tool drift workflow v1.1.0, which also checks the Go version in `go.mod` and opens an issue when a newer patch release of its line exists or the line reaches its end of life. Found internally from backlog item 382.

- 2026-10-24
  - The continuous integration (CI) secret scan downloads gitleaks 8.30.1, up from 8.21.2, verified by its checksum, and the download accepts only HTTPS with Transport Layer Security (TLS) 1.2 or later (`curl --proto "=https" --tlsv1.2`), so a redirect cannot drop it to plain HTTP. Found internally from backlog item 381.

- 2026-10-23
  - The secret scan now covers the history of the checked-out commit (`--log-opts="HEAD"`), so a secret on another branch no longer fails every run; checkouts no longer keep their credentials.
  - A weekly Tool drift job opens an issue when the gitleaks pin falls behind its latest release, and a pre-commit push hook runs gitleaks over the commits being pushed.
  - Added SMART self-test metrics for Advanced Technology Attachment (ATA) and NVM Express (NVMe) disks, read from the output the SMART collector already fetches: `zfs_smart_self_test_passed` and `zfs_smart_self_test_age_seconds` for the newest completed or failed test of each type, and `zfs_smart_self_test_in_progress`. The ATA self-test log counts lifetime hours in 16 bits, so the age is corrected for wraparound.
  - Added the SmartSelfTestFailed and SmartSelfTestOverdue example alerts.
  - Work now merges into `main` by squash-merged pull request; the `develop` branch is retired. Release candidate tags go on `main` commits, and a release is promoted by tagging the release candidate's commit, with no fast-forward of `main`.
  - Dependabot now opens its pull requests against `main`, and `scripts/next-version.sh` reads `origin/main` by default.
  - CI tool versions now live where Dependabot updates them: the Python tools in `ci/requirements.txt`, actionlint and the golangci-lint version in `.pre-commit-config.yaml`, and govulncheck in a separate `ci/tools/go.mod` module that stays out of the exporter's build.
  - Dependabot now also watches `ci`, `ci/tools`, and the pre-commit hooks; gitleaks stays pinned with its checksum in the workflow.

- 2026-10-22
  - Raised the required Go version to 1.27.3, which fixes GO-2026-6809: the standard library `crypto/x509` package now distrusts compromised intermediate certificates, and the exporter's TLS support called into the affected code.
  - Continuous integration (CI) now also runs on every push of `main` and every Monday, so new vulnerability advisories surface without a commit.
  - Added a secret scan job that runs gitleaks over the full history of an unshallow clone.
  - The Lint job now runs yamllint, actionlint, and the remaining pre-commit hooks, so each documented gate runs on every pull request; the separate Check YAML workflow, which skipped pushes to open pull requests and unrelated file changes, is removed.
  - Pinned govulncheck, the lint tools, and the runner image (`ubuntu-24.04`) to versions instead of `latest`.

- 2026-10-14
  - `scripts/next-version.sh` prints the command that fast-forwards `main` without a release when only `ignore/` pull requests were merged since the last release.
  - Fixed the pool collector reporting a failure on a host with no ZFS pools: OpenZFS 2.4 prints nothing for `zpool list -j` there, which now counts as no pools. Empty `zpool list` output while `zpool status` reports pools is still an error.
  - Fixed the FreeBSD rc.d script leaving `service zpool_status_exporter start` or `restart` attached to the caller's terminal: daemon(8) now runs with `-f`, so the command returns over SSH. The exporter's output still goes to syslog.

- 2026-10-13
  - `scripts/next-version.sh` now reads squash-merged pull requests: it takes the pull request number from each commit subject and looks up its branch prefix with the GitHub CLI (gh).
  - Rewrote the exporter: pool, virtual device (vdev), scan, I/O rate and latency, Adaptive Replacement Cache (ARC), kernel statistic, dataset, and Self-Monitoring, Analysis and Reporting Technology (SMART) metrics under the `zfs_` namespace. Every earlier metric name is replaced.
  - Collectors now run in the background on their own intervals (10 seconds; datasets 1 minute; SMART 10 minutes), and scrapes return their latest results.
  - Pool and vdev data now come from `zpool status -j` and `zpool list -j`, which requires OpenZFS 2.3 or later.
  - Every vdev series now carries its pool, vdev, type, allocation class, partition, and disk, and `zfs_disk_info` and `zfs_smart_device_info` carry model, serial number, and World Wide Name (WWN).
  - The SMART collector no longer wakes disks in standby, skips enclosure devices, and reports smartctl exit status bits as metrics instead of failures.
  - The default port is now 10058, and command-line flags now use kingpin with the Prometheus exporter toolkit, which adds optional Transport Layer Security (TLS) and basic authentication.
  - Added Linux support on a best-effort basis, tested against synthesized data only.
  - Added FreeBSD rc.d and Linux systemd service files, FreeBSD package and RPM (Red Hat Package Manager) package builds, a manual page, example alerting rules, and an example Grafana dashboard that is not packaged.
  - Added tests that run every collector against output captured on a FreeBSD 15.1 host, and a check that keeps the README metric table in step with the code.
  - Replaced the release workflow: signed release candidate tags on `develop` build and publish the packages, and promoting a release candidate to `main` republishes the same files after checking their checksums and attestations.
  - Replaced the removed `::set-output` workflow command, added Dependabot for GitHub Actions and Go modules, and added version comments to pinned action commits.
