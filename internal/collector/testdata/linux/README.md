# Linux test data

Every file is real output of the smoke test (`scripts/smoke-test.sh`).

| Files | Captured | Changed |
|---|---|---|
| `lsblk-sata.json`, `smartctl-*` | 2026-12-24, AlmaLinux 9.9 virtual machine, smartctl 7.2 | Nothing |
| All others | 2026-12-22, hosted Ubuntu 26.04 runner, OpenZFS 2.4.1, a pool of two mirrored files | The pool is renamed to `tank`, and the GUIDs and the World Wide Name (WWN) are replaced |

The virtual machine's Serial Advanced Technology Attachment (SATA) disks are
emulated by QEMU, with serial numbers and WWNs that `packaging/test/check-rpm-vm.sh`
sets. The smoke test asks `zfs get` for every property and `zpool iostat` for
the averages since the import, where the exporter asks for less.
