# Metrics

## Labels and joins

Every virtual device (vdev) series carries:

| Label | Holds |
|---|---|
| `pool` | The pool |
| `vdev` | The name ZFS shows, such as `gpt/chassis02` |
| `vdev_type` | The kind, such as `mirror`, `raidz`, or `disk` |
| `class` | `normal`, `log`, `special`, `dedup`, `l2cache`, or `spare` |
| `device` | The partition, such as `ada2p1` |
| `disk` | The disk, such as `ada2` |

`zfs_disk_info` and `zfs_smart_device_info` carry the model, serial number, and
World Wide Name (WWN). The second joins Self-Monitoring, Analysis and Reporting
Technology (SMART) data to vdevs:

```promql
# SMART temperature labelled with the disk name that vdev series use
zfs_smart_temperature_celsius * on (device) group_left (disk) zfs_smart_device_info

# Days since each pool's last completed scan
(time() - zfs_pool_scan_end_time_seconds) / 86400
```

## Example alerts and dashboard

The packages do not install these:

- [`examples/alerts.yml`](../examples/alerts.yml): Prometheus alerting rules, with
  example limits
- [`examples/alerts_test.yml`](../examples/alerts_test.yml): their unit tests
- [`examples/grafana-dashboard.json`](../examples/grafana-dashboard.json): a
  Grafana dashboard to import, choosing a Prometheus data source

After changing a rule:

```sh
promtool check rules examples/alerts.yml
promtool test rules examples/alerts_test.yml
```

## Metric list

Abbreviations: input/output (I/O), Advanced Technology Attachment (ATA), Small
Computer System Interface (SCSI), and Serial Attached SCSI (SAS).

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
| `zfs_pool_block_clone_ratio` | gauge | `pool` | Space the cloned blocks would need without cloning, divided by the space they use. |
| `zfs_pool_block_clone_saved_bytes` | gauge | `pool` | Space saved by block cloning. |
| `zfs_pool_block_clone_used_bytes` | gauge | `pool` | Space used by cloned blocks. |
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
| `zfs_pool_raidz_expand_end_time_seconds` | gauge | `pool` | Unix time the last RAID-Z expansion finished; absent unless it finished. |
| `zfs_pool_raidz_expand_reflowed_bytes` | gauge | `pool` | Bytes copied by the current or last RAID-Z expansion. |
| `zfs_pool_raidz_expand_start_time_seconds` | gauge | `pool` | Unix time the current or last RAID-Z expansion started. |
| `zfs_pool_raidz_expand_state` | gauge | `pool`, `state` | State of the current or last RAID-Z expansion; always 1. |
| `zfs_pool_raidz_expand_to_reflow_bytes` | gauge | `pool` | Bytes the running RAID-Z expansion has to copy; absent when it finished. |
| `zfs_pool_raidz_expand_waiting_for_resilver` | gauge | `pool` | Whether the RAID-Z expansion is paused until a resilver ends or errors are cleared (1) or not (0). |
| `zfs_pool_read_bytes_per_second` | gauge | `pool` | Bytes read per second over the last interval. |
| `zfs_pool_read_operations_per_second` | gauge | `pool` | Read operations per second over the last interval. |
| `zfs_pool_removal_copied_bytes` | gauge | `pool` | Bytes copied by the current or last device removal. |
| `zfs_pool_removal_end_time_seconds` | gauge | `pool` | Unix time the last device removal finished; absent unless it finished. |
| `zfs_pool_removal_mapping_memory_bytes` | gauge | `pool` | Memory that holds the mappings of removed devices. |
| `zfs_pool_removal_start_time_seconds` | gauge | `pool` | Unix time the current or last device removal started. |
| `zfs_pool_removal_state` | gauge | `pool`, `state` | State of the current or last device removal; always 1. |
| `zfs_pool_removal_to_copy_bytes` | gauge | `pool` | Bytes the current or last device removal has to copy. |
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
| `zfs_vdev_trim_end_time_seconds` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Unix time the last manual trim finished; absent unless it finished. |
| `zfs_vdev_trim_errors_total` | counter | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Trim errors since the pool was imported, automatic trims included; absent before the first manual trim. |
| `zfs_vdev_trim_state` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk`, `state` | State of the last manual trim of a leaf vdev; always 1. The trim series are absent for a device that cannot trim. |
| `zfs_vdev_trim_to_trim_bytes` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Bytes the current or last manual trim has to trim; absent after a finished trim once the pool is imported again. |
| `zfs_vdev_trim_trimmed_bytes` | gauge | `pool`, `vdev`, `vdev_type`, `class`, `device`, `disk` | Bytes trimmed by the current or last manual trim; can stay below the bytes to trim. Absent with them. |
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

Also exported: Go runtime metrics (`go_*`),
`zpool_status_exporter_build_info`, `process_cpu_seconds_total`,
`process_resident_memory_bytes`, and `process_start_time_seconds`. On Linux the
Prometheus client library adds more `process_*` metrics.
