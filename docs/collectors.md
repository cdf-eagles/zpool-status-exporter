# Collectors

| Collector | Default interval | Source | Disable with |
|---|---|---|---|
| pool | 10s | `zpool status -j -t`, `zpool list -j`, `geom`/`glabel` or `lsblk` | `--no-collector.pool` |
| iostat | 10s | `zpool iostat -Hpvl -y 10 1` | `--no-collector.iostat` |
| arc | 10s | `sysctl kstat.zfs.misc.arcstats` or `/proc/spl/kstat/zfs/arcstats` | `--no-collector.arc` |
| kstat | 10s | `sysctl kstat.zfs` or `/proc/spl/kstat/zfs` | `--no-collector.kstat` |
| datasets | 1m | `zfs get -Hp` | `--no-collector.datasets` |
| smart | 10m | `smartctl --scan-open`, `smartctl -j -x -n standby` | `--no-collector.smart` |

Collectors run in the background; a scrape returns their latest results and never
waits for a command.

## Collector health

- `zfs_exporter_collector_up`, `zfs_exporter_collector_duration_seconds`, and
  `zfs_exporter_collector_last_success_timestamp_seconds` describe the last run
  only, so a failure between two scrapes can go unseen.
- `zfs_exporter_collector_runs_total` and
  `zfs_exporter_collector_failures_total` count all runs and failed runs since
  start. The example alert `ZfsExporterCollectorFlapping` uses their ratio.
- A failed run removes the collector's metrics until it next succeeds. While the
  pool collector fails, no alert on a pool or virtual device (vdev) series can
  fire, so use `ZfsPoolCollectorFailing` from
  [`examples/alerts.yml`](../examples/alerts.yml).

## pool

- The `zfs_vdev_trim_` series describe trims started with `zpool trim`, not
  `autotrim`; only `zfs_vdev_trim_errors_total` counts both. A device that cannot
  trim, such as most spinning disks, has none.
- The `zfs_pool_raidz_expand_` and `zfs_pool_removal_` series describe the last
  RAID-Z expansion and device removal. A pool that never had one has no such
  series.

## iostat

Each run samples one full interval, so the rates have no gaps.
[Latency histograms](configuration.md#latency-histograms) are optional.

## datasets

- `zfs_dataset_key_available` is 0 when an encrypted dataset's key is not loaded,
  as after a reboot.
- `zfs_dataset_mounted` is 0 when ZFS should have mounted a filesystem and did
  not. A dataset ZFS never mounts by itself (`canmount` is `off` or `noauto`, or
  `mountpoint` is `none` or `legacy`) has no such series, so 0 is always a
  failure. Datasets given to a jail or a container are not told apart.
- `zfs_dataset_snapshots_changed_timestamp_seconds` is when a snapshot was last
  made or removed, so it stands still only when both have stopped.

## smart

Reads Self-Monitoring, Analysis and Reporting Technology (SMART) data. It needs
[root](configuration.md#running-without-root). On Linux it is tested
only on NVM Express (NVMe) disks and on emulated Serial Advanced Technology
Attachment (SATA) disks.

### Sleeping disks

Regular queries do not wake a sleeping disk (`-n standby`). The device scan may,
so it runs only at start, every six hours, and on the first run after a disk is
added, removed, or replaced (its name or serial number changes). A removed disk's series end with
that scan. Enclosure devices are skipped.

### Self-tests

For Advanced Technology Attachment (ATA) and NVMe disks, from the
log in the output already fetched:

- `zfs_smart_self_test_passed` and `zfs_smart_self_test_age_seconds` describe the
  newest test of each `type` (`short`, `extended`, `conveyance`, `selective`, or
  `other`) that completed or failed. Tests aborted by the host or a reset are
  skipped.
- The age counts power-on time, so a disk that is off does not age.
- `zfs_smart_self_test_in_progress` is 1 while a test runs.
- A disk that never ran a self-test has no self-test series.
- The log is short (19 tests on the ATA disks tested, 20 on the NVMe drive): with
  a daily short test, an extended test drops out after 19 days, and its series
  with it. Alert on the newest test of any type, as `SmartSelfTestOverdue` does.

### Small Computer System Interface (SCSI) disks

Serial Attached SCSI (SAS) and other SCSI disks have no attributes, and their
self-tests are not read yet. They export:

- `zfs_smart_scsi_grown_defects`, the size of the grown defect list
- `zfs_smart_scsi_errors_corrected_total` and
  `zfs_smart_scsi_errors_uncorrected_total`, by read, verify, and write

Corrected errors are normal, even many. Alert when the other two rise, as
`examples/alerts.yml` does. These metrics are tested against published `smartctl`
output, not on a disk.
