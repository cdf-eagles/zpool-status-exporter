#!/bin/sh
#
# Install OpenZFS and the .rpm, then run both of its systemd units against a
# pool on two disks, which are erased. Run as root in the AlmaLinux virtual
# machine that check-rpm-vm.sh starts, which copies the files here.
#
# Usage: check-rpm-guest.sh <disk> <disk>

set -eu

if [ "$#" -ne 2 ]; then
    echo "usage: $0 <disk> <disk>" >&2
    exit 64
fi

here=$(cd "$(dirname "$0")" && pwd)

dnf install -y "${here}/zfs-release.rpm"
# The default repository serves OpenZFS 2.2, which has no JSON output.
dnf install -y --disablerepo=zfs --enablerepo=zfs-latest-kmod zfs
modprobe zfs
dnf install -y "${here}/zpool-status-exporter.rpm"
systemctl --version | head -n 1
smartctl --version | head -n 1
echo "SELinux: $(getenforce)"
systemd-analyze verify --man=no \
    /usr/lib/systemd/system/zpool-status-exporter.service \
    /usr/lib/systemd/system/zpool-status-exporter-unprivileged.service

for unit in zpool-status-exporter zpool-status-exporter-unprivileged; do
    SMOKE_TEST_UNIT="${unit}" SMOKE_TEST_DISKS="$1 $2" \
        sh "${here}/smoke-test.sh" /usr/bin/zpool-status-exporter "${here}/smoke/${unit}"
done
smartctl -j -x -n standby -d sat "$(readlink -f "$1")" > "${here}/smoke/smartctl.json" || true
