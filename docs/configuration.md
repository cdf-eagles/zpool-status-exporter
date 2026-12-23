# Configuration

`zpool-status-exporter --help` and `zpool-status-exporter(8)` list every flag
with its default.

## Setting flags

| | FreeBSD | Linux |
|---|---|---|
| Any flag | `sysrc zpool_status_exporter_args='--no-collector.smart.attribute-limits'` | `ZPOOL_STATUS_EXPORTER_ARGS` in `/etc/sysconfig/zpool-status-exporter` (dnf) or `/etc/default/zpool-status-exporter` (apt) |
| Listen address | `sysrc zpool_status_exporter_listen_address=192.0.2.10:10058` | `--web.listen-address` in the same variable |
| Apply | `service zpool_status_exporter restart` | `systemctl restart` with the unit you enabled |

The exporter runs `zpool`, `smartctl`, and its other programs from the operating
system's usual paths and does not search `PATH`. For a program elsewhere, such as
OpenZFS built from source, set its `--path.*` flag to an absolute path.

## Running without root

Only the Self-Monitoring, Analysis and Reporting Technology (SMART) collector
needs root: `smartctl` needs raw disk access. To run without it, as the
`zpool_status_exporter` user the packages create:

- FreeBSD: `sysrc zpool_status_exporter_smart=NO`, then restart the service. The
  user and group are number 710, or the next free number.
- Linux: `systemctl disable --now zpool-status-exporter`, then
  `systemctl enable --now zpool-status-exporter-unprivileged`. The units share a
  configuration file and conflict with each other.

## Securing the listener

By default the exporter listens on every interface without encryption or
authentication, and its metrics name pools, datasets, and disks with their serial
numbers and World Wide Names (WWNs). Restrict who can read them:

- Listen on one address ([Setting flags](#setting-flags)).
- Turn on Transport Layer Security (TLS), basic authentication, or both: copy
  [`examples/web-config.yml`](../examples/web-config.yml), name the copy, and
  restart the exporter.

  | | FreeBSD | Linux |
  |---|---|---|
  | Copy to | `/usr/local/etc/zpool-status-exporter/web-config.yml` | `/etc/zpool-status-exporter/web-config.yml` |
  | Name it with | `sysrc zpool_status_exporter_web_config=<file>` | `--web.config.file=<file>` in `ZPOOL_STATUS_EXPORTER_ARGS` |

The exporter's user, and no other, must be able to read the file and the TLS
key: for `zpool_status_exporter`, owner `root`, group `zpool_status_exporter`,
and mode 0640. The file is read on each request, so a new certificate or
password needs no restart. Basic authentication covers `/healthz` too.

## Latency histograms

`zfs_pool_latency_seconds` and `zfs_vdev_latency_seconds` are averages of the last
interval, which hide a few slow operations among many fast ones. Histograms show
them, but add many series, so they are off by default:

| Flag | Exports | Series |
|---|---|---|
| `--collector.iostat.histograms=off` | Nothing (default) | 0 |
| `--collector.iostat.histograms=pool` | `zfs_pool_latency_histogram_seconds` | 176 for each pool |
| `--collector.iostat.histograms=vdev` | Also `zfs_vdev_latency_histogram_seconds` | 176 for each pool and virtual device (vdev) |
| `--collector.iostat.histogram-buckets=full` with either | All 37 OpenZFS buckets, not 14 | 429, not 176 |

```promql
# The wait for a disk that 99 of 100 operations stay below, by pool
histogram_quantile(0.99, sum by (instance, pool, op, le) (
  rate(zfs_pool_latency_histogram_seconds_bucket{queue="disk"}[10m])
))
```

- The 14 buckets run from 1 microsecond to 17 seconds, each four times the last;
  each of the 37 is twice the last. A quantile is only as exact as its bucket.
- Changing the buckets changes the `le` labels, so a quantile over a range that
  holds the change is wrong.
- Counts start when a pool is imported.
- OpenZFS keeps no sum. `_sum` is estimated from the middle of each bucket, as in
  `zpool iostat`: at most half too high or a quarter too low.
- Their health is reported as the collector `iostat_histograms`, and
  `--no-collector.iostat` turns them off too.

## Exporting fewer series

Everything but the histograms is exported by default. These flags change only
what is exported, not the commands that run:

| Flag | Effect |
|---|---|
| `--collector.datasets.include=<regexp>` | Export only matching datasets |
| `--collector.datasets.exclude=<regexp>` | Leave out matching datasets, even included ones |
| `--collector.kstat.groups=<list>` | Export only these comma-separated groups: `abd`, `dbuf`, `dmu_tx`, `dnode`, `fm`, `vdev_mirror`, `zfetch`, and `zil` (the metric name after `zfs_`). Empty exports none |
| `--no-collector.smart.attribute-limits` | Leave out `zfs_smart_attribute_worst` and `zfs_smart_attribute_threshold`, half of an Advanced Technology Attachment (ATA) disk's attribute series |

The dataset flags cover every `zfs_dataset_` series. They take
[Go regular expressions](https://pkg.go.dev/regexp/syntax) that must match the
whole name: `tank/build` matches that dataset alone, and `tank/build(/.*)?` also
everything below it. The group list does not affect the kstat collector's
per-pool and per-dataset series.

Set the dataset expressions as variables, not arguments, because a service
manager's shell would interpret their special characters:

```sh
# FreeBSD
sysrc zpool_status_exporter_datasets_exclude='tank/build(/.*)?'

# Linux, in the file that holds ZPOOL_STATUS_EXPORTER_ARGS
ZPOOL_STATUS_EXPORTER_DATASETS_EXCLUDE='tank/build(/.*)?'
```

The include variables end in `_include` and `_INCLUDE`. The exporter reads the
uppercase variables wherever it runs, and a flag wins over its variable.
