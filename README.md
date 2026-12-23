# zpool-status-exporter

[![CI](https://github.com/cdf-eagles/zpool-status-exporter/actions/workflows/ci.yaml/badge.svg?branch=main)](https://github.com/cdf-eagles/zpool-status-exporter/actions/workflows/ci.yaml?query=branch%3Amain)
[![Release](https://github.com/cdf-eagles/zpool-status-exporter/actions/workflows/release.yaml/badge.svg)](https://github.com/cdf-eagles/zpool-status-exporter/actions/workflows/release.yaml)
[![CodeQL](https://github.com/cdf-eagles/zpool-status-exporter/actions/workflows/github-code-scanning/codeql/badge.svg)](https://github.com/cdf-eagles/zpool-status-exporter/actions/workflows/github-code-scanning/codeql)

A Prometheus exporter for ZFS. It reports pool and virtual device (vdev)
health, capacity, errors, scrub and resilver progress, I/O rates and
latencies, Adaptive Replacement Cache (ARC) and other kernel statistics,
dataset space, and Self-Monitoring, Analysis and Reporting Technology (SMART)
data for every disk.

FreeBSD is the primary platform. Linux support is best effort: continuous
integration (CI) runs every collector but SMART against a file-backed pool on
Ubuntu 26.04, and the SMART collector is not tested on Linux.

## Requirements

- OpenZFS 2.3 or later (the exporter reads `zpool status -j` and
  `zpool list -j`). FreeBSD 15.1 ships OpenZFS 2.4.
- smartmontools 7 or later for the SMART collector.
- The programs where the operating system's own packages put them, such as
  `/sbin/zpool` on FreeBSD and `/usr/sbin/zpool` on Linux; `PATH` is not
  searched. For a program elsewhere, such as OpenZFS built from source, set its
  `--path.*` flag to an absolute path; `--help` lists the flags and defaults.
- Root privileges for the SMART collector only: `smartctl` needs raw disk
  access. Every other command works unprivileged, and the packages create a
  `zpool_status_exporter` user to run the exporter without SMART data: set
  `sysrc zpool_status_exporter_smart=NO` on FreeBSD, or enable
  `zpool-status-exporter-unprivileged` in place of `zpool-status-exporter` on
  Linux.

## Install

- FreeBSD 15 (amd64): install the package from the account's package
  repository, [packages](https://github.com/cdf-eagles/packages), and
  `pkg upgrade` then installs each new release:

  ```sh
  sudo mkdir -p /usr/local/etc/ssl/pkg /usr/local/etc/pkg/repos
  sudo fetch -o /usr/local/etc/ssl/pkg/py-findbig.rsa.pub https://cdf-eagles.github.io/packages/py-findbig.rsa.pub
  sudo fetch -o /usr/local/etc/pkg/repos/packages.conf https://cdf-eagles.github.io/packages/packages.conf
  sudo pkg update
  sudo pkg install zpool-status-exporter
  ```

  The repository's catalogue is signed with the RSA key `py-findbig.rsa.pub`
  (see the [packages README](https://github.com/cdf-eagles/packages#keys)).
  Without the repository, download `zpool-status-exporter-<version>.pkg`
  from the GitHub release and `pkg add` it; `pkg upgrade` then offers no new
  releases. Either way, enable and start the exporter with
  `sysrc zpool_status_exporter_enable=YES` and
  `service zpool_status_exporter start`, and set extra flags with
  `sysrc zpool_status_exporter_args="..."`. The package creates the
  `zpool_status_exporter` user and group with number 710, or the next free
  number where 710 is taken.
- Linux (x86_64) with dnf: Red Hat Enterprise Linux (RHEL) 9 or 10, its
  rebuilds such as Rocky Linux and AlmaLinux, and Fedora install the RPM (Red
  Hat Package Manager) package from the account's package repository,
  [packages](https://github.com/cdf-eagles/packages), and `dnf upgrade`
  then installs each new release:

  ```sh
  sudo curl -fsSLo /etc/yum.repos.d/packages.repo https://cdf-eagles.github.io/packages/packages.repo
  sudo dnf install zpool-status-exporter
  ```

  dnf asks once to import the repository's signing key; check its
  fingerprint against the one in the
  [packages README](https://github.com/cdf-eagles/packages#keys) before
  accepting. Edit `/etc/sysconfig/zpool-status-exporter`, then
  `systemctl enable --now zpool-status-exporter`, or
  `systemctl enable --now zpool-status-exporter-unprivileged` to run without
  SMART data as the `zpool_status_exporter` user the package creates; the two
  units share the configuration file and conflict with each other. The same signed package is
  attached to each GitHub release; its public key is
  `packaging/packages-signing.asc`.

The exporter listens on port 10058 and serves metrics at `/metrics` and a
health check at `/healthz`. See `zpool-status-exporter --help` or the
`zpool-status-exporter(8)` manual page for every flag.

### Securing the listener

By default the exporter listens on every interface with plain HTTP and no
authentication. Its metrics name pools and datasets, and disks with their serial
numbers and World Wide Names (WWNs), so restrict who can read them:

- Listen on one address, such as `192.0.2.10:10058`: set
  `zpool_status_exporter_listen_address` with `sysrc` on FreeBSD, or
  `--web.listen-address` in `/etc/sysconfig/zpool-status-exporter` on Linux.
- Turn on Transport Layer Security (TLS), basic authentication, or both with a
  web configuration file. `examples/web-config.yml` is a start: put your copy at
  `/usr/local/etc/zpool-status-exporter/web-config.yml` on FreeBSD or
  `/etc/zpool-status-exporter/web-config.yml` on Linux, and restart the exporter
  with `sysrc zpool_status_exporter_web_config=<file>` on FreeBSD, or
  `--web.config.file=<file>` in `/etc/sysconfig/zpool-status-exporter` on Linux.

The file and the TLS key must be readable by the user that runs the exporter and
by no other: for the `zpool_status_exporter` user, owner `root`, group
`zpool_status_exporter`, and mode 0640. The exporter reads the file again on
each request, so a renewed certificate or a changed password needs no restart.
Basic authentication covers `/healthz` too, so a health check needs the
password as well.

## Collectors

| Collector | Default interval | Source | Disable with |
|---|---|---|---|
| pool | 10s | `zpool status -j`, `zpool list -j`, `geom`/`glabel` or `lsblk` | `--no-collector.pool` |
| iostat | 10s | `zpool iostat -Hpvl -y 10 1` | `--no-collector.iostat` |
| arc | 10s | `sysctl kstat.zfs.misc.arcstats` or `/proc/spl/kstat/zfs/arcstats` | `--no-collector.arc` |
| kstat | 10s | `sysctl kstat.zfs` or `/proc/spl/kstat/zfs` | `--no-collector.kstat` |
| datasets | 1m | `zfs get -Hp` | `--no-collector.datasets` |
| smart | 10m | `smartctl --scan-open`, `smartctl -j -x -n standby` | `--no-collector.smart` |

Collectors run in the background on their own schedules, and a scrape only
returns their latest results, so scrapes never wait for a command. The iostat
collector samples one full interval per run, so its rates cover time without
gaps. The SMART collector passes `-n standby` so its regular queries do not
wake a sleeping disk, and it skips enclosure devices that `smartctl
--scan-open` lists. The device scan itself opens every device and may wake
disks, so it runs only at start, every six hours, and on the first run after a
disk is added, removed, or replaced (its name or serial number changes). A
removed disk's series end with that run.

The datasets collector also tells three states that space alone does not show.
`zfs_dataset_key_available` is 0 for an encrypted dataset whose key is not
loaded, as after a reboot. `zfs_dataset_mounted` is 0 for a filesystem that ZFS
should have mounted and did not; a dataset that it never mounts by itself
(`canmount` is `off` or `noauto`, or `mountpoint` is `none` or `legacy`) has no
such series, so 0 always means a failure. A dataset given to a jail or a
container is not told apart. `zfs_dataset_snapshots_changed_timestamp_seconds`
is the time a snapshot was last made or removed, so it stands still only when
both have stopped.

The SMART collector also reads each disk's self-test log, from the output it
already fetches. For Advanced Technology Attachment (ATA) and NVM Express
(NVMe) disks, `zfs_smart_self_test_passed` and
`zfs_smart_self_test_age_seconds` describe the newest test of each `type`
(`short`, `extended`, `conveyance`, `selective`, or `other`) that completed
or failed; tests aborted by the host or a reset are skipped. The age is the
device's power-on time since that test, so a disk that is powered off does not
age. `zfs_smart_self_test_in_progress` is 1 while a test runs. A disk that has
never run a self-test exports no self-test series, and a log holds a fixed
number of tests (19 on the ATA disks used for the tests, 20 on the NVMe
drive): with a daily short test, an extended test leaves the log after 19 days
and its series goes with it. Alert on the newest test of any type, as
`SmartSelfTestOverdue` in `examples/alerts.yml` does.

A Serial Attached SCSI (SAS) or other SCSI disk has no attributes. It exports
the size of its grown defect list (`zfs_smart_scsi_grown_defects`) and the read,
verify, and write errors it did and did not correct
(`zfs_smart_scsi_errors_corrected_total` and
`zfs_smart_scsi_errors_uncorrected_total`), and no self-test series yet.
Corrected errors are normal and can be many; alert on the other two when they
rise, as `examples/alerts.yml` does. These are tested against published
`smartctl` output, not on a disk.

### Latency histograms

`zfs_pool_latency_seconds` and `zfs_vdev_latency_seconds` are averages of the
last interval, which hide a few slow operations among many fast ones. OpenZFS
also counts every operation by its wait, and the iostat collector exports those
counts as Prometheus histograms on request. They are off by default because
they add many series:

| Flags | Exports | Series |
|---|---|---|
| `--collector.iostat.histograms=off` | None, the default | 0 |
| `--collector.iostat.histograms=pool` | `zfs_pool_latency_histogram_seconds` | 176 for each pool |
| `--collector.iostat.histograms=vdev` | Also `zfs_vdev_latency_histogram_seconds` | 176 for each pool and each vdev |
| `--collector.iostat.histogram-buckets=full` with either | All 37 buckets of OpenZFS instead of 14 | 429 in place of 176 |

The 14 coarse buckets run from 1 microsecond to 17 seconds, each four times the
one before; the full ones double. A quantile is only as exact as the bucket it
falls in. Changing the buckets changes the `le` labels, so a quantile over a
range that holds the change is wrong. The counts start when a pool is imported.
OpenZFS keeps no sum, so `_sum` is estimated from the middle of each bucket, as
`zpool iostat` does for its own averages: at most half too high or a quarter
too low. The histograms report their health as the collector
`iostat_histograms`, and `--no-collector.iostat` turns them off too.

```promql
# The wait for a disk that 99 of 100 operations stay below, by pool
histogram_quantile(0.99, sum by (instance, pool, op, le) (
  rate(zfs_pool_latency_histogram_seconds_bucket{queue="disk"}[10m])
))
```

### Exporting fewer series

Everything but the latency histograms is exported by default. These flags leave some out; the commands the exporter runs stay the
same.

| Flag | Effect |
|---|---|
| `--collector.datasets.include=<regexp>` | Export only the datasets whose whole name matches |
| `--collector.datasets.exclude=<regexp>` | Leave out the datasets whose whole name matches, even when included |
| `--collector.kstat.groups=<list>` | Export only these groups, comma-separated: `abd`, `dbuf`, `dmu_tx`, `dnode`, `fm`, `vdev_mirror`, `zfetch`, and `zil`, the part of the metric name after `zfs_`. An empty list exports none |
| `--no-collector.smart.attribute-limits` | Leave out `zfs_smart_attribute_worst` and `zfs_smart_attribute_threshold`, half of the series of an ATA disk's attributes |

The dataset flags cover the space metrics and the I/O counters, every
`zfs_dataset_` series. They take
[Go regular expressions](https://pkg.go.dev/regexp/syntax), and a dataset does
not stand for the ones below it: `tank/build` matches that dataset alone, and
`tank/build(/.*)?` matches it and everything below. The kstat collector's
per-pool and per-dataset series do not depend on the group list.

A service manager's shell would interpret the special characters of an
expression, so set the two dataset expressions as variables instead of
arguments. On FreeBSD:

```sh
sysrc zpool_status_exporter_datasets_exclude='tank/build(/.*)?'
sysrc zpool_status_exporter_args='--no-collector.smart.attribute-limits'
```

On Linux, in `/etc/sysconfig/zpool-status-exporter`:

```sh
ZPOOL_STATUS_EXPORTER_DATASETS_EXCLUDE='tank/build(/.*)?'
```

`ZPOOL_STATUS_EXPORTER_DATASETS_INCLUDE` and
`ZPOOL_STATUS_EXPORTER_DATASETS_EXCLUDE` are read from the environment wherever
the exporter runs, and a flag wins over its variable.

`zfs_exporter_collector_up`, `zfs_exporter_collector_duration_seconds`, and
`zfs_exporter_collector_last_success_timestamp_seconds` report the health of
each collector. A failed run removes that collector's metrics until it next
succeeds, so while the pool collector fails no rule on a pool or vdev series
can fire; `ZfsPoolCollectorFailing` in `examples/alerts.yml` is the critical
alert for that case. Each of these gauges describes only the last run,
so a failure between two scrapes can go unseen.
`zfs_exporter_collector_runs_total` and
`zfs_exporter_collector_failures_total` count every run and every failed run
from zero at start, and `ZfsExporterCollectorFlapping` alerts on their ratio.

## Labels and joins

Every vdev series carries `pool`, `vdev` (the name ZFS shows, such as
`gpt/chassis02`), `vdev_type`, `class` (`normal`, `log`, `special`, `dedup`,
`l2cache`, or `spare`), `device` (the partition, such as `ada2p1`), and `disk`
(such as `ada2`). `zfs_disk_info` and `zfs_smart_device_info` carry the model,
serial number, and World Wide Name (WWN), so SMART data joins to vdevs:

```promql
# SMART temperature labelled with the disk name that vdev series use
zfs_smart_temperature_celsius * on (device) group_left (disk) zfs_smart_device_info

# Days since each pool's last completed scan
(time() - zfs_pool_scan_end_time_seconds) / 86400
```

`examples/alerts.yml` holds example Prometheus alerting rules (their limits are
examples too), `examples/alerts_test.yml` holds unit tests for them, and
`examples/grafana-dashboard.json` is an example Grafana dashboard (pools,
vdevs, I/O, ARC, SMART, datasets, and collector health) to import with
Grafana's dashboard import, choosing a Prometheus data source. The packages
install none of these files. After changing a rule, run:

```sh
promtool check rules examples/alerts.yml
promtool test rules examples/alerts_test.yml
```

![The example Grafana dashboard: pool health, capacity, fragmentation, scrub age, and pool I/O](docs/images/grafana-dashboard.png)

## Metrics

<!-- metrics-table:start -->
| Metric | Type | Labels | Description |
|---|---|---|---|
| `zfs_dataset_available_bytes` | gauge | `pool`, `dataset`, `type` | Space available to the dataset. |
| `zfs_dataset_compress_ratio` | gauge | `pool`, `dataset`, `type` | Compression ratio achieved for the dataset. |
| `zfs_dataset_key_available` | gauge | `pool`, `dataset`, `type` | Whether the encryption key of the dataset is loaded (1) or not (0); absent without encryption. |
| `zfs_dataset_logical_referenced_bytes` | gauge | `pool`, `dataset`, `type` | Data referenced before compression. |
| `zfs_dataset_logical_used_bytes` | gauge | `pool`, `dataset`, `type` | Space used before compression. |
| `zfs_dataset_mounted` | gauge | `pool`, `dataset`, `type` | Whether the filesystem is mounted (1) or not (0); absent where ZFS does not mount it by itself (canmount is not on, or mountpoint is none or legacy). |
| `zfs_dataset_quota_bytes` | gauge | `pool`, `dataset`, `type` | Quota of the dataset; 0 means none. |
| `zfs_dataset_read_bytes_total` | counter | `pool`, `dataset` | Bytes read from the dataset. |
| `zfs_dataset_reads_total` | counter | `pool`, `dataset` | Read operations on the dataset. |
| `zfs_dataset_referenced_bytes` | gauge | `pool`, `dataset`, `type` | Data referenced by the dataset. |
| `zfs_dataset_refquota_bytes` | gauge | `pool`, `dataset`, `type` | Reference quota of the dataset; 0 means none. |
| `zfs_dataset_refreservation_bytes` | gauge | `pool`, `dataset`, `type` | Reference reservation of the dataset. |
| `zfs_dataset_reservation_bytes` | gauge | `pool`, `dataset`, `type` | Reservation of the dataset. |
| `zfs_dataset_snapshots_changed_timestamp_seconds` | gauge | `pool`, `dataset`, `type` | Time a snapshot of the dataset was last made or removed; absent before the first. |
| `zfs_dataset_unlinked_total` | counter | `pool`, `dataset` | Files deleted on the dataset. |
| `zfs_dataset_unlinks_total` | counter | `pool`, `dataset` | Files queued for deletion on the dataset. |
| `zfs_dataset_used_by_children_bytes` | gauge | `pool`, `dataset`, `type` | Space used by descendants of the dataset. |
| `zfs_dataset_used_by_dataset_bytes` | gauge | `pool`, `dataset`, `type` | Space used by the dataset itself. |
| `zfs_dataset_used_by_refreservation_bytes` | gauge | `pool`, `dataset`, `type` | Space used by the dataset's refreservation. |
| `zfs_dataset_used_by_snapshots_bytes` | gauge | `pool`, `dataset`, `type` | Space used by snapshots of the dataset. |
| `zfs_dataset_used_bytes` | gauge | `pool`, `dataset`, `type` | Space used by the dataset and its descendants. |
| `zfs_dataset_volume_size_bytes` | gauge | `pool`, `dataset`, `type` | Logical size of a volume. |
| `zfs_dataset_writes_total` | counter | `pool`, `dataset` | Write operations on the dataset. |
| `zfs_dataset_written_bytes_total` | counter | `pool`, `dataset` | Bytes written to the dataset. |
| `zfs_dataset_written_since_snapshot_bytes` | gauge | `pool`, `dataset`, `type` | Data written since the latest snapshot. |
| `zfs_disk_info` | gauge | `disk`, `model`, `serial`, `wwn` | Disk identity from the operating system; always 1. |
| `zfs_exporter_collector_duration_seconds` | gauge | `collector` | Duration of the last run of a collector. |
| `zfs_exporter_collector_failures_total` | counter | `collector` | Failed runs of a collector since the exporter started. |
| `zfs_exporter_collector_last_success_timestamp_seconds` | gauge | `collector` | Unix time of the last successful run of a collector. |
| `zfs_exporter_collector_runs_total` | counter | `collector` | Finished runs of a collector, failed ones included, since the exporter started. |
| `zfs_exporter_collector_up` | gauge | `collector` | Whether the last run of a collector succeeded (1) or failed (0). |
| `zfs_pool_allocated_bytes` | gauge | `pool` | Space allocated in the pool. |
| `zfs_pool_capacity_ratio` | gauge | `pool` | Fraction of the pool allocated (0 to 1). |
| `zfs_pool_checkpoint_bytes` | gauge | `pool` | Space held by the pool checkpoint. |
| `zfs_pool_data_errors` | gauge | `pool` | Number of known data errors in the pool. |
| `zfs_pool_dedup_ratio` | gauge | `pool` | Deduplication ratio of the pool. |
| `zfs_pool_expand_size_bytes` | gauge | `pool` | Unused space the pool could grow into. |
| `zfs_pool_fragmentation_ratio` | gauge | `pool` | Free-space fragmentation of the pool (0 to 1). |
| `zfs_pool_free_bytes` | gauge | `pool` | Free space in the pool. |
| `zfs_pool_latency_histogram_seconds` | histogram | `pool`, `op`, `queue` | I/O wait since the pool was imported, by operation and queue; the sum is estimated from the middle of each bucket. Exported with --collector.iostat.histograms=pool or vdev. |
| `zfs_pool_latency_seconds` | gauge | `pool`, `op`, `queue` | Average I/O wait over the last interval, by operation and queue. |
| `zfs_pool_needs_attention` | gauge | `pool` | Whether zpool status prints a status message for the pool (1) or not (0). |
| `zfs_pool_read_bytes_per_second` | gauge | `pool` | Bytes read per second over the last interval. |
| `zfs_pool_read_operations_per_second` | gauge | `pool` | Read operations per second over the last interval. |
| `zfs_pool_scan_end_time_seconds` | gauge | `pool` | Unix time the last scan finished; absent unless the last scan finished. |
| `zfs_pool_scan_errors` | gauge | `pool` | Errors found by the current or last scan. |
| `zfs_pool_scan_examined_bytes` | gauge | `pool` | Bytes examined by the current or last scan. |
| `zfs_pool_scan_issued_bytes` | gauge | `pool` | Bytes issued by the current or last scan. |
| `zfs_pool_scan_paused` | gauge | `pool` | Whether the scan is paused (1) or not (0). |
| `zfs_pool_scan_repaired_bytes` | gauge | `pool` | Bytes repaired by the current or last scan. |
| `zfs_pool_scan_start_time_seconds` | gauge | `pool` | Unix time the current or last scan started. |
| `zfs_pool_scan_state` | gauge | `pool`, `function`, `state` | Current or last scan (scrub, resilver, or error scrub) of the pool; always 1. |
| `zfs_pool_scan_to_examine_bytes` | gauge | `pool` | Bytes the current or last scan has to examine. |
| `zfs_pool_size_bytes` | gauge | `pool` | Pool size. |
| `zfs_pool_state` | gauge | `pool`, `state` | Pool state; 1 for the current state, 0 for the others. |
| `zfs_pool_write_bytes_per_second` | gauge | `pool` | Bytes written per second over the last interval. |
| `zfs_pool_write_operations_per_second` | gauge | `pool` | Write operations per second over the last interval. |
| `zfs_smart_attribute_raw_value` | gauge | `device`, `id`, `attribute` | Raw value of an ATA SMART attribute. |
| `zfs_smart_attribute_threshold` | gauge | `device`, `id`, `attribute` | Failure threshold of an ATA SMART attribute. |
| `zfs_smart_attribute_value` | gauge | `device`, `id`, `attribute` | Normalized value of an ATA SMART attribute. |
| `zfs_smart_attribute_worst` | gauge | `device`, `id`, `attribute` | Worst normalized value of an ATA SMART attribute. |
| `zfs_smart_device_info` | gauge | `device`, `disk`, `model`, `serial`, `wwn`, `firmware`, `protocol` | Identity of a device read by smartctl; always 1. |
| `zfs_smart_device_standby` | gauge | `device` | Whether the device was in standby or sleep and was not woken (1) or not (0). |
| `zfs_smart_device_up` | gauge | `device` | Whether smartctl returned SMART data for the device (1) or not (0). |
| `zfs_smart_error_log_entries` | gauge | `device` | Entries in the device error log. |
| `zfs_smart_exit_status_bit` | gauge | `device`, `bit`, `meaning` | smartctl exit status bits 2 to 7; 1 when the bit is set. |
| `zfs_smart_healthy` | gauge | `device` | Whether the SMART overall health self-assessment passed (1) or failed (0). |
| `zfs_smart_power_cycles` | gauge | `device` | Device power cycle count. |
| `zfs_smart_power_on_seconds` | gauge | `device` | Device power-on time. |
| `zfs_smart_scsi_errors_corrected_total` | counter | `device`, `operation` | Errors a SCSI or SAS disk corrected, by operation (read, verify, or write), from its own error counter log. |
| `zfs_smart_scsi_errors_uncorrected_total` | counter | `device`, `operation` | Errors a SCSI or SAS disk could not correct, by operation (read, verify, or write), from its own error counter log. |
| `zfs_smart_scsi_grown_defects` | gauge | `device` | Defects in the grown defect list of a SCSI or SAS disk, which it found since it was made. |
| `zfs_smart_self_test_age_seconds` | gauge | `device`, `type` | Device power-on time since the latest conclusive self-test of the type. |
| `zfs_smart_self_test_in_progress` | gauge | `device` | Whether the device is running a self-test (1) or not (0). |
| `zfs_smart_self_test_passed` | gauge | `device`, `type` | Whether the latest conclusive self-test of the type passed (1) or failed (0); aborted tests are skipped. |
| `zfs_smart_temperature_celsius` | gauge | `device` | Current device temperature. |
| `zfs_vdev_allocated_bytes` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Space allocated on the vdev. |
| `zfs_vdev_checksum_errors` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Checksum errors on the vdev since the last zpool clear. |
| `zfs_vdev_fragmentation_ratio` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Free-space fragmentation of a top-level vdev (0 to 1). |
| `zfs_vdev_latency_histogram_seconds` | histogram | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk`, `op`, `queue` | I/O wait since the pool was imported, by operation and queue; the sum is estimated from the middle of each bucket. Exported with --collector.iostat.histograms=vdev. |
| `zfs_vdev_latency_seconds` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk`, `op`, `queue` | Average I/O wait over the last interval, by operation and queue. |
| `zfs_vdev_read_bytes_per_second` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Bytes read per second over the last interval. |
| `zfs_vdev_read_errors` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Read errors on the vdev since the last zpool clear. |
| `zfs_vdev_read_operations_per_second` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Read operations per second over the last interval. |
| `zfs_vdev_size_bytes` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Size of the vdev (physical size for a leaf vdev). |
| `zfs_vdev_slow_ios` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Slow I/O operations on a leaf vdev since the last zpool clear. |
| `zfs_vdev_state` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk`, `state` | Virtual device (vdev) state; 1 for the current state, 0 for the others. |
| `zfs_vdev_write_bytes_per_second` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Bytes written per second over the last interval. |
| `zfs_vdev_write_errors` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Write errors on the vdev since the last zpool clear. |
| `zfs_vdev_write_operations_per_second` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Write operations per second over the last interval. |
| `zfs_abd_*` | untyped |  | ZFS abdstats kernel statistic; one metric per statistic name. |
| `zfs_arc_*` | untyped |  | ZFS Adaptive Replacement Cache (ARC) kernel statistic; one metric per statistic name. |
| `zfs_dbuf_*` | untyped |  | ZFS dbufstats kernel statistic; one metric per statistic name. |
| `zfs_dmu_tx_*` | untyped |  | ZFS dmu_tx kernel statistic; one metric per statistic name. |
| `zfs_dnode_*` | untyped |  | ZFS dnodestats kernel statistic; one metric per statistic name. |
| `zfs_fm_*` | untyped |  | ZFS fm kernel statistic; one metric per statistic name. |
| `zfs_pool_iostats_*` | counter (`_total`) | `pool` | ZFS per-pool I/O kernel statistic; one metric per statistic name. |
| `zfs_smart_nvme_*` | gauge | `device` | NVM Express (NVMe) SMART health log field; one metric per statistic name. |
| `zfs_vdev_mirror_*` | untyped |  | ZFS vdev_mirror_stats kernel statistic; one metric per statistic name. |
| `zfs_zfetch_*` | untyped |  | ZFS zfetchstats kernel statistic; one metric per statistic name. |
| `zfs_zil_*` | untyped |  | ZFS zil kernel statistic; one metric per statistic name. |
<!-- metrics-table:end -->

The exporter also exports its own Go runtime metrics (`go_*`), its build
information (`zpool_status_exporter_build_info`), and its processor time,
resident memory, and start time (`process_cpu_seconds_total`,
`process_resident_memory_bytes`, and `process_start_time_seconds`). On Linux
the Prometheus client library adds more `process_*` metrics.

## Development

```sh
go test -race ./...
golangci-lint run ./...
go tool -modfile=ci/tools/go.mod govulncheck ./...
pre-commit run --all-files
```

CI takes its tool versions from files Dependabot
updates: the Python tools from `ci/requirements.txt`, actionlint and the
golangci-lint version from `.pre-commit-config.yaml`, and govulncheck,
go-licenses, nfpm, and cyclonedx-gomod from `ci/tools/go.mod`, a separate
module that stays out of the exporter's build. CI scans each of those four with
govulncheck and checks the licenses of the modules it links.
gitleaks is pinned with its checksum in `.github/workflows/ci.yaml`, and the
weekly run's Tool drift job opens an issue when it falls behind its latest
release. The secret scan covers the history of the checked-out commit: on a
pull request, `main` plus the pull request. `pre-commit install` also installs
a push hook that runs gitleaks over the commits being pushed, so a commit that
holds a secret is refused before it leaves the workstation.

The Snyk job tests the exporter's module (`go.mod`) and the Python tools
pinned in `ci/requirements.txt`, and fails on any high or critical dependency
issue. It reads the `SNYK_TOKEN` secret, which is set both
as an Actions secret and as a Dependabot secret, because Dependabot's pull
requests cannot read Actions secrets. The Snyk CLI is pinned with its checksum
in `.github/workflows/ci.yaml`.

The SonarCloud job runs the tests with a coverage profile (`coverage.out`),
then sends the analysis and the coverage to SonarCloud with pysonar,
configured by `sonar-project.properties`, and fails when the quality gate
fails, which includes 80 percent coverage of new code. It reads its SonarCloud
token from Amazon Web Services (AWS) Systems Manager Parameter Store through a
role it assumes with the run's OpenID Connect (OIDC) token; the role's Amazon
Resource Name (ARN) is the `AWS_SONARCLOUD_ROLE_ARN` secret. It runs on pushes
to `main` and on pull requests from this repository's own branches; Dependabot
and fork pull requests receive no OIDC token and skip it, and `main` is
analysed when their change merges.

The tests run every collector against command output captured on a FreeBSD
15.1 host (`internal/collector/testdata/freebsd`, with serial numbers, WWNs,
and pool GUIDs replaced). External commands go through the `runner.Runner`
interface, so tests use `runner.Fake`, and the `runner.Exec` tests replace
`exec.Command` with a helper process. A test keeps the metric table above in
step with the code; regenerate it with
`UPDATE_README=1 go test ./internal/collector -run TestReadmeMetricTable`.

CI also runs the built exporter against a real pool: `scripts/smoke-test.sh`
creates a mirror of two files, writes to a dataset, scrubs the pool, starts
the exporter, and checks that every collector except smart succeeds and that
the metrics describe the pool and the exporter's own process. The `Smoke test
on FreeBSD` jobs run it in virtual machines of the oldest and the newest
supported FreeBSD release, now 15.1 and 15.2, and `Smoke test on Linux` on
the runner with the distribution's OpenZFS package. Every job runs it twice,
as root and as the `zpool_status_exporter` user. The FreeBSD jobs also build
the package, install it, and start the exporter through its rc script in both
modes (`packaging/test/check-freebsd-pkg.sh`).
Each job uploads the metrics and the command output the collectors read as an
artifact. To run it by hand, as root, on a host with OpenZFS 2.3 or later:

```sh
sudo sh scripts/smoke-test.sh /path/to/zpool-status-exporter
```

Benchmarks in `internal/collector/bench_test.go` run each collector, a
scrape, and the parsers over the same captured output. Compare a change with
benchstat (`go install golang.org/x/perf/cmd/benchstat@latest`), which reports
whether a difference is statistically significant:

```sh
go test ./internal/collector -run '^$' -bench . -benchmem -count 10 > /tmp/old.txt
# apply the change, then:
go test ./internal/collector -run '^$' -bench . -benchmem -count 10 > /tmp/new.txt
benchstat /tmp/old.txt /tmp/new.txt
```

Add `-cpuprofile cpu.prof -memprofile mem.prof` to one benchmark and open the
profiles with `go tool pprof` to see where the time and the allocations go.
The hand-written `sysctl` line parsers are held to the regular expressions
they replaced by fuzz tests; run one for longer with
`go test ./internal/collector -run '^$' -fuzz '^FuzzSysctlLine$' -fuzztime 1m`.
A failing input is written under `internal/collector/testdata/fuzz`; commit it
with the fix so the test keeps it.

## Releases

Work is squash merged into `main` through pull requests from `fix/`,
`feat/`, `major/`, `build/`, or `ignore/` branches. A release is cut from
`main`:

1. `scripts/next-version.sh` proposes the next version from the branch
   prefixes of the pull requests merged since the last tag (it looks them up
   with the GitHub CLI, `gh`).
2. A signed release candidate tag `vX.Y.Z-rc.N` on a `main` commit builds the
   binary archives and the FreeBSD and RPM packages, each with its license
   texts, writes a software bill of materials (SBOM) for each binary, and
   publishes a pre-release.
   The RPM package is signed with the package repository's OpenPGP key (the
   `PACKAGES_SIGNING_KEY` secret, which must match
   `packaging/packages-signing.asc`), and the workflow checks its signature,
   installs it, and removes it on AlmaLinux 9 and 10 before publishing.
3. After the release candidate is proven, the same commit is tagged
   `vX.Y.Z`. The release workflow publishes the release candidate's own
   files, checked against their checksums and their attestations of build
   provenance and SBOM.
4. The final release then opens a pull request on
   [packages](https://github.com/cdf-eagles/packages) that adds the RPM
   package, its SHA-256 checksum, and the release candidate tag to
   `sources/zpool-status-exporter.txt`
   (`scripts/update-package-repository.sh`). It signs in as a GitHub App
   installed only on that repository (the `PACKAGES_APP_CLIENT_ID` variable
   and the `PACKAGES_APP_PRIVATE_KEY` secret). Once the pull request is
   merged by hand, dnf offers the release as an upgrade.

`build/`, `dependabot/`, and `ignore/` pull requests do not bump the version
and ship with the next release.

From v1.4.0, each release holds an SBOM in CycloneDX JSON format for the FreeBSD
and the Linux binary, `zpool-status-exporter-<version>-<os>-amd64.cdx.json`: the
Go standard library and every linked module, with versions. It is attested for
the archive and the package that carry the binary. To verify a downloaded file
and its SBOM with the GitHub CLI:

```sh
gh attestation verify zpool-status-exporter-1.4.0.pkg \
  --repo cdf-eagles/zpool-status-exporter --predicate-type https://cyclonedx.org/bom
```

Without `--predicate-type`, the command verifies the build provenance.

See `CHANGELOG.md` for changes.

## Licenses

The files in this repository are under the [BSD 3-Clause license](LICENSE), except the SCSI test data in `internal/collector/testdata/smartctl_exporter`: it is copied from [smartctl_exporter](https://github.com/prometheus-community/smartctl_exporter) under the Apache License 2.0, whose text is beside it. No release file contains it.

The release archives, the RPM package, and the FreeBSD package hold a statically linked Go program, so they also contain the Go standard library and the modules it links, each under its own license: the Prometheus modules (`client_golang`, `client_model`, `common`, `exporter-toolkit`, and `procfs`), `coreos/go-systemd`, `mwitkow/go-conntrack`, and `go.yaml.in/yaml` (Apache 2.0); `alecthomas/kingpin`, `alecthomas/units`, `beorn7/perks`, `cespare/xxhash`, `golang-jwt/jwt`, `jpillora/backoff`, `mdlayher/socket` (Linux only), `mdlayher/vsock`, and `pandatix/go-abnf` (MIT); and the Go standard library, the `golang.org/x` modules, `google/uuid`, `google.golang.org/protobuf`, `munnerz/goautoneg`, and `xhit/go-str2duration` (BSD 3-Clause).

Each of them ships with those license texts: this repository's `LICENSE`, the Go standard library's, and the `LICENSE` and `NOTICE` files of every linked module, under `third_party/` by module path. They are at the top of each release archive (`zpool-status-exporter-<version>-<os>-amd64.tar.gz`), in `/usr/share/licenses/zpool-status-exporter/` from the RPM package, and in `/usr/local/share/licenses/zpool-status-exporter-<version>/` from the FreeBSD package. The release build collects them with [go-licenses](https://github.com/google/go-licenses), pinned in `ci/tools/go.mod`, and fails if a linked module's license is not on `ci/allowed-licenses`; CI runs the same check on every pull request. To list the modules built into a binary, with their versions:

```shell
go version -m zpool-status-exporter
```

Each module's source is at its module path, and the [Go module mirror](https://proxy.golang.org) keeps every published version.
