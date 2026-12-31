# zpool-status-exporter

[![CI](https://github.com/cdf-eagles/zpool-status-exporter/actions/workflows/ci.yaml/badge.svg?branch=main)](https://github.com/cdf-eagles/zpool-status-exporter/actions/workflows/ci.yaml?query=branch%3Amain)
[![Release](https://github.com/cdf-eagles/zpool-status-exporter/actions/workflows/release.yaml/badge.svg)](https://github.com/cdf-eagles/zpool-status-exporter/actions/workflows/release.yaml)
[![CodeQL](https://github.com/cdf-eagles/zpool-status-exporter/actions/workflows/github-code-scanning/codeql/badge.svg)](https://github.com/cdf-eagles/zpool-status-exporter/actions/workflows/github-code-scanning/codeql)

A Prometheus exporter for ZFS: pool and virtual device (vdev) health, capacity,
errors, scrubs, resilvers, trims, input/output (I/O) rates and latencies,
Adaptive Replacement Cache (ARC) and other kernel statistics, datasets, and disk
Self-Monitoring, Analysis and Reporting Technology (SMART) data.

FreeBSD on amd64 is the primary platform. Linux support, on amd64 and arm64, is
best effort: every collector is tested there, SMART only on NVM Express (NVMe)
disks and on emulated Serial Advanced Technology Attachment (SATA) disks.

![The example Grafana dashboard: pool health, capacity, fragmentation, scrub age, and pool I/O](docs/images/grafana-dashboard.png)

## Documentation

- [Configuration](docs/configuration.md): flags, running without root, securing
  the listener, latency histograms, and exporting fewer series
- [Collectors](docs/collectors.md): what each one reads and leaves out
- [Metrics](docs/metrics.md): every metric, joins, and example alerts and
  dashboard
- [Contributing](CONTRIBUTING.md), [releases](RELEASES.md), and
  [changelog](CHANGELOG.md)

`zpool-status-exporter --help` and `zpool-status-exporter(8)` list every flag.

## Requirements

- OpenZFS 2.3 or later, for `zpool status -j` and `zpool list -j` (FreeBSD 15.1
  ships 2.4)
- For SMART data only: smartmontools 7 or later, and
  [root privileges](docs/configuration.md#running-without-root)

## Install

The account's [package repository](https://github.com/cdf-eagles/packages) offers
each new release as an upgrade.

### FreeBSD 15 (amd64)

```sh
sudo mkdir -p /usr/local/etc/ssl/pkg /usr/local/etc/pkg/repos
sudo fetch -o /usr/local/etc/ssl/pkg/py-findbig.rsa.pub https://cdf-eagles.github.io/packages/py-findbig.rsa.pub
sudo fetch -o /usr/local/etc/pkg/repos/packages.conf https://cdf-eagles.github.io/packages/packages.conf
sudo pkg update
sudo pkg install zpool-status-exporter
sudo sysrc zpool_status_exporter_enable=YES
sudo service zpool_status_exporter start
```

The RSA key `py-findbig.rsa.pub` signs the whole FreeBSD catalogue.

### Linux with dnf (x86_64 and aarch64)

Red Hat Enterprise Linux (RHEL) 9 and 10, rebuilds such as Rocky Linux and
AlmaLinux, and Fedora. For aarch64, from version 1.5.0 of the exporter:

```sh
sudo curl -fsSLo /etc/yum.repos.d/packages.repo https://cdf-eagles.github.io/packages/packages.repo
sudo dnf install zpool-status-exporter
sudo systemctl enable --now zpool-status-exporter
```

Before accepting the signing keys, compare each fingerprint with the
[published ones](https://github.com/cdf-eagles/packages#keys).

### Linux with apt (amd64 and arm64)

Debian 13 and Ubuntu 26.04, from version 1.5.0 of the exporter:

```sh
sudo install -d -m 0755 /etc/apt/keyrings
sudo curl -fsSLo /etc/apt/keyrings/packages-signing.asc https://cdf-eagles.github.io/packages/packages-signing.asc
sudo curl -fsSLo /etc/apt/sources.list.d/packages.sources https://cdf-eagles.github.io/packages/packages.sources
sudo apt update
sudo apt install zpool-status-exporter
sudo systemctl enable --now zpool-status-exporter
```

Debian keeps OpenZFS (`zfsutils-linux`) in its `contrib` section, which a default
installation does not enable.

### Without the package repository

Install the same package from a
[GitHub release](https://github.com/cdf-eagles/zpool-status-exporter/releases)
with `pkg add`, `dnf install`, or `apt install ./<file>`, then start the service
as above. It gets no upgrades.

For FreeBSD on arm64 a release has only an archive,
`zpool-status-exporter-<version>-freebsd-arm64.tar.gz`, from version 1.5.0. It is
not tested, and it installs no service.

## Use

The exporter serves `/metrics` and the health check `/healthz` on port 10058.

**By default anyone who can reach the port can read the metrics**, which name
pools, datasets, and disk serial numbers:
[secure the listener](docs/configuration.md#securing-the-listener).

## Licenses

This repository is under the [BSD 3-Clause license](LICENSE), except the Small Computer System Interface (SCSI) test data in `internal/collector/testdata/smartctl_exporter`, copied from [smartctl_exporter](https://github.com/prometheus-community/smartctl_exporter) under the Apache License 2.0 (its text is beside it). No release file contains that data.

The release archives and packages hold a statically linked Go program, which contains:

- Apache 2.0: the Prometheus modules (`client_golang`, `client_model`, `common`, `exporter-toolkit`, and `procfs`), `coreos/go-systemd`, `mwitkow/go-conntrack`, and `go.yaml.in/yaml`
- MIT: `alecthomas/kingpin`, `alecthomas/units`, `beorn7/perks`, `cespare/xxhash`, `golang-jwt/jwt`, `jpillora/backoff`, `mdlayher/socket` (Linux only), `mdlayher/vsock`, and `pandatix/go-abnf`
- BSD 3-Clause: the Go standard library, the `golang.org/x` modules, `google/uuid`, `google.golang.org/protobuf`, `munnerz/goautoneg`, and `xhit/go-str2duration`

Each archive and package ships this repository's `LICENSE`, the Go standard library's, and every linked module's `LICENSE` and `NOTICE` files (under `third_party/`):

- Archive: at the top level
- RPM (Red Hat Package Manager) package: `/usr/share/licenses/zpool-status-exporter/`
- Debian package: `/usr/share/doc/zpool-status-exporter/`
- FreeBSD package: `/usr/local/share/licenses/zpool-status-exporter-<version>/`

The build collects them with [go-licenses](https://github.com/google/go-licenses) and fails on a license not in `ci/allowed-licenses`, as does every pull request's check.

`go version -m zpool-status-exporter` lists the linked modules and versions. Their source is at each module path, and the [Go module mirror](https://proxy.golang.org) keeps every published version.
