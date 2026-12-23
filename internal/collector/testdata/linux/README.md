# Linux test data

Every file but `lsblk-synthesized.json` is real output of the smoke test
(`scripts/smoke-test.sh`), captured on 2026-12-22 on a hosted Ubuntu 26.04
runner with OpenZFS 2.4.1 and a pool of two mirrored files. The pool is renamed
to `tank`, and the GUIDs and the World Wide Name (WWN) are replaced. The smoke
test asks `zfs get` for every property and `zpool iostat` for the averages since
the import, where the exporter asks for less.

`lsblk-synthesized.json` is written by hand from the documented format of
util-linux `lsblk --json`, because the runner has one disk: it holds SATA disks
and a DVD drive. Replace it with captured output when a Linux host with such
disks is available. No SMART data is captured on Linux.
