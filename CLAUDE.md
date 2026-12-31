# zpool-status-exporter: repository conventions

Repository-specific rules only. Rules shared by every repository (backlog,
evidence, delivery, and public-repository writing rules) live outside this
repository and are not repeated here.

## Scope and design

- Prometheus exporter for ZFS. FreeBSD (amd64) is the primary target; Linux
  (amd64 and arm64) is best effort until it is tested on a live host.
- Data comes from command output (`zpool`, `zfs`, `smartctl`, `geom`,
  `glabel`, `lsblk`, `sysctl`) and the Linux kstat files. Prefer JSON output
  (`-j --json-int`) where OpenZFS offers it; `zpool iostat` has none in
  OpenZFS 2.4, so it is parsed as `-Hp` text.
- Operating-system code sits behind the `collector.Platform` interface. Both
  implementations are untagged so tests and linters cover them on any host;
  only `DefaultPlatform` and `sysctlRaw` in `internal/process` use build
  tags. Builds use `CGO_ENABLED=0`.
- Collectors run on schedules in the background; scrapes never run commands.
- Metric names use the `zfs_` namespace and the Prometheus naming rules (base
  units, `_total` only on counters, ratios from 0 to 1). Register every fixed
  metric through `gauge`/`counter` in the collector package, and regenerate
  the table in `docs/metrics.md` with
  `UPDATE_DOCS=1 go test ./internal/collector -run TestMetricTable`.
- Libraries: `prometheus/client_golang`, `prometheus/common`,
  `prometheus/exporter-toolkit`, `alecthomas/kingpin/v2`, and
  `golang.org/x/sys/unix` (FreeBSD's sysctl). Keep `go.mod` on
  the latest stable Go release.

## Tests

- Every external command goes through `runner.Runner`; tests use
  `runner.Fake`, and `runner.Exec` is tested with a helper process.
- Test data is real output captured from a host, with serial numbers, WWNs,
  and pool GUIDs replaced (`internal/collector/testdata`). Never write
  fixtures from an assumed format.
  Output that another project captured and publishes is allowed when no such
  hardware is at hand and its license is on the allow-list; keep its license
  and source beside it, as `smartctl_exporter/` does.
- A new test must fail against the code before the fix.
- `scripts/smoke-test.sh` runs the built exporter against a file-backed pool,
  as root; CI runs it in FreeBSD 15.1 and 15.2 virtual machines and on Linux
  runners for amd64 and arm64. The main ruleset requires these jobs, all but
  the arm64 one, by name, so a FreeBSD release change edits the matrix in
  `ci.yaml`, never the job names.
  A metric family the smoke test should hold is added to its checks.
- A change made for speed or memory is measured with the benchmarks in
  `internal/collector/bench_test.go`: `-benchmem -count 10` before and after,
  compared with benchstat. A parser rewritten for speed keeps a test that
  holds it to the parser it replaced.
- Gates before staging: `go test -race ./...` (coverage at least 90 percent),
  `golangci-lint run ./...` for `GOOS=linux` and `GOOS=freebsd` with the
  committed `.golangci.yml`, `go tool -modfile=ci/tools/go.mod govulncheck ./...`,
  `shellcheck -s sh` on every shell script, `yamllint .`,
  `arbitre --profile correctness`, `pre-commit run --all-files`, and, for the example alerting rules,
  `promtool check rules examples/alerts.yml` and
  `promtool test rules examples/alerts_test.yml`.
  golangci-lint must be built with the Go version in `go.mod`.
- CI tool versions live in `ci/requirements.txt`, `.pre-commit-config.yaml`,
  and `ci/tools/go.mod`, where Dependabot updates them; never pin one in a
  workflow `env:` block unless it is a release download verified by checksum
  or `PYTHON_VERSION`, the full patch release of Python that
  `actions/setup-python` installs in every job that runs Python.
- A tool added to `ci/tools/go.mod` is also added to the two steps of
  `ci.yaml` that check that module: the govulncheck scan of the built tools
  and their license check.

## Scripts and packaging

- Support scripts are POSIX `sh` and shellcheck-clean; they run on macOS and
  FreeBSD, so no GNU-only options. Python, if ever needed, is 3.12 or later
  with type hints and pylint.
- The exporter runs as root only for the SMART collector (smartctl needs raw
  disk access). Without it, it runs as the `zpool_status_exporter` user the
  packages create: number 710 on FreeBSD when free, allocated by the system on
  Linux.
- Packaging: `packaging/freebsd` (rc.d script, manifest, `build-pkg.sh`),
  `packaging/linux` (systemd unit, sysconfig, scriptlets), and
  `packaging/nfpm.yaml` (RPM, signed with the package repository's OpenPGP
  key, and an unsigned `.deb`; `packaging/test/` checks them on AlmaLinux 9 and
  10, Debian 13, and Ubuntu 26.04, on amd64 and arm64). Keep the manual
  page in `docs/` in step with the flags. The Linux smoke job runs both
  systemd units on Ubuntu, and `packaging/test/check-rpm-vm.sh` runs them from
  the installed RPM in AlmaLinux 9 and 10 virtual machines.

## Branches and releases

- `main` only. Work branches use the prefixes `fix/`, `feat/`,
  `major/`, `build/`, and `ignore/` and are squash merged into `main` by
  pull request. The prefix decides the version bump; `next-version.sh` reads
  it from each squash commit's pull request number with `gh`.
- `scripts/next-version.sh` proposes the next version. A signed
  `vX.Y.Z-rc.N` tag on a `main` commit builds and publishes a pre-release; release
  candidate artifacts carry the plain `X.Y.Z` version so they can be promoted
  unchanged.
- Promotion: push a signed `vX.Y.Z` tag on the release candidate's commit.
  The release workflow republishes the release candidate's files after
  checking their checksums and attestations.
- `build/`, `dependabot/`, and `ignore/` pull requests do not bump the
  version and ship with the next release.
