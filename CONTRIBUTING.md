# Contributing

Pull requests are squash merged into `main`. The branch prefix sets the
[next version](RELEASES.md#versions).

## Checks

```sh
go test -race ./...
golangci-lint run ./...
go tool -modfile=ci/tools/go.mod govulncheck ./...
pre-commit run --all-files
```

`pre-commit install` adds a push hook that refuses commits holding a secret.

## Tests

- The test data in `internal/collector/testdata/freebsd` was captured on FreeBSD
  15.1, with serial numbers, World Wide Names (WWNs), and the pools' globally
  unique identifiers (GUIDs) replaced.
- External commands go through `runner.Runner`. Tests use `runner.Fake`; those of
  `runner.Exec` replace `exec.Command` with a helper process.
- After changing a metric, regenerate the table in
  [docs/metrics.md](docs/metrics.md), which a test compares with the code:

  ```sh
  UPDATE_DOCS=1 go test ./internal/collector -run TestMetricTable
  ```

- Fuzz tests hold the `sysctl` line parsers to the regular expressions they
  replaced. Commit a failing input, written under
  `internal/collector/testdata/fuzz`, with its fix. To fuzz for longer:

  ```sh
  go test ./internal/collector -run '^$' -fuzz '^FuzzSysctlLine$' -fuzztime 1m
  ```

### Smoke test

Creates a file-backed mirror, writes to it, scrubs it, starts the exporter, and
checks every collector except smart, and the metrics. It needs root and OpenZFS
2.3 or later:

```sh
sudo sh scripts/smoke-test.sh /path/to/zpool-status-exporter
```

On Linux, `SMOKE_TEST_UNIT=<unit>` tests an installed systemd unit instead.
`SMOKE_TEST_DISKS="<disk> <disk>"` makes the pool from two empty disks, which it
erases, and also checks that their vdevs and SMART data name the right disks.

### Benchmarks

`internal/collector/bench_test.go` covers each collector, a scrape, and the
parsers. Compare a change with benchstat
(`go install golang.org/x/perf/cmd/benchstat@latest`), which reports whether a
difference is statistically significant:

```sh
go test ./internal/collector -run '^$' -bench . -benchmem -count 10 > /tmp/old.txt
# apply the change, then:
go test ./internal/collector -run '^$' -bench . -benchmem -count 10 > /tmp/new.txt
benchstat /tmp/old.txt /tmp/new.txt
```

To see where time and allocations go, add
`-cpuprofile cpu.prof -memprofile mem.prof` to one benchmark and open the profiles
with `go tool pprof`.

## Continuous integration

Jobs of the continuous integration (CI) workflow, `.github/workflows/ci.yaml`:

| Job | Does |
|---|---|
| Lint | golangci-lint for Linux and FreeBSD, shellcheck, yamllint, the pre-commit hooks, and promtool on the example alerts |
| Secret scan | gitleaks over the checked-out commit's history |
| Test and build | Tests with at least 90 percent coverage, govulncheck, and linked modules' licenses against `ci/allowed-licenses` |
| Smoke test on Linux | The smoke test, and both systemd units, on Ubuntu 26.04 with its OpenZFS package, on amd64 and on arm64 |
| Smoke test on AlmaLinux | The RPM package, installed in AlmaLinux 9 and 10 virtual machines with Security-Enhanced Linux (SELinux) enforcing: both systemd units against a pool on two emulated Serial Advanced Technology Attachment (SATA) disks, SMART data included (`packaging/test/check-rpm-vm.sh`). Not a required check, because a new AlmaLinux minor release can precede its OpenZFS packages |
| Smoke test on FreeBSD | The smoke test, and the package and its rc script with and without the smart collector (`packaging/test/check-freebsd-pkg.sh`), on the oldest and the newest supported release (15.1 and 15.2) |
| Security scan | Scans the source code, the dependencies, and any Dockerfiles with open-source scanners. [Security scan](https://github.com/cdf-eagles/.github/blob/main/docs/security-scan.md) says what fails and how to accept a finding |
| Snyk | Weekly and by hand; fails on a high or critical issue in `go.mod` or `ci/requirements.txt` |
| SonarCloud | Sends the analysis and test coverage, and fails when the quality gate does, which includes 80 percent coverage of new code. Runs on `main` and on this repository's own pull requests |
| Weekly report | Weekly; opens an issue when the security scan or Snyk fails |
| Tool drift | Weekly; opens an issue when Go, Python, gitleaks, promtool, or the Snyk command-line tool is behind its latest release |

The smoke tests run as root and as the `zpool_status_exporter` user, and upload
the metrics and the command output as an artifact.

### Tool versions

| Tools | Pinned in | Updated by |
|---|---|---|
| Python tools | `ci/requirements.txt` | Dependabot |
| arbitre and golangci-lint | `.pre-commit-config.yaml` | Dependabot |
| govulncheck, go-licenses, nfpm, and cyclonedx-gomod | `ci/tools/go.mod`, a module apart from the exporter's build; CI runs govulncheck and a license check on them | Dependabot |
| Go | `go.mod`, `ci/tools/go.mod`, and the golangci-lint hook | Hand |
| gitleaks, promtool, the Snyk command-line tool, and Python | `.github/workflows/ci.yaml`, all but Python with a checksum | Hand |

### Package cooldown

CI installs no Python package released less than seven days ago
(`PIP_UPLOADED_PRIOR_TO` in `ci.yaml`), and Dependabot's version updates wait the
same seven days.

Its security updates do not wait, so CI fails on one for a Python package until
the release is seven days old. To merge it sooner, push a commit to its branch
that sets `PIP_UPLOADED_PRIOR_TO` to `P0D` in `ci.yaml`, and restore `P7D` once
the release is seven days old.

### Secrets

- `SNYK_TOKEN` is an Actions secret.
- `AWS_SONARCLOUD_ROLE_ARN` is the Amazon Resource Name (ARN) of an Amazon Web
  Services (AWS) role. The SonarCloud job assumes it with the run's OpenID Connect
  (OIDC) token and reads the SonarCloud token from Systems Manager Parameter
  Store. Dependabot and fork pull requests get no OIDC token and skip the job;
  `main` is analyzed after their merge.
