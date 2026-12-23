# SCSI test data from smartctl_exporter

Real `smartctl --json` output, copied from the `testdata` folder of
[prometheus-community/smartctl_exporter](https://github.com/prometheus-community/smartctl_exporter)
at commit 219b31b5b02f403d91b5d47179401d2f4295898b, because no Serial Attached SCSI
(SAS) disk is available to capture from. That project publishes it under the
Apache License 2.0, in `LICENSE` here, and redacted the serial numbers.
Changed here: a newline is added at the end of each JSON file.

| File | Disk | Holds |
|---|---|---|
| `HITACHI_H109060SESUN600G_10.json` | SAS, smartctl 7.3 | corrected errors, a verify counter, no grown defects |
| `SEAGATE_ST373453LC_26.json` | parallel SCSI, smartctl 7.4 | 260 grown defects, uncorrected errors, no verify counter |

The commands ran without `-x`, so there is no self-test log in them.
