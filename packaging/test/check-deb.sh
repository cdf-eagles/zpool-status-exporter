#!/bin/sh
#
# Install the .deb, check the installed files and the exporter's version,
# remove it, install it again, purge it, and install it once more. Run as
# root in a Debian or Ubuntu container.
#
# Usage: check-deb.sh <version> <deb>
#
# <deb> is an absolute path; apt takes any other for a package name.

set -eu

if [ "$#" -ne 2 ]; then
    echo "usage: $0 <version> <deb>" >&2
    exit 64
fi

version=$1
deb=$2
config=/etc/default/zpool-status-exporter

fail() {
    echo "check-deb: $*" >&2
    exit 1
}

install_deb() {
    apt-get install -y --no-install-recommends "${deb}"
}

# The container images leave out manual pages and most of /usr/share/doc.
rm -f /etc/dpkg/dpkg.cfg.d/docker* /etc/dpkg/dpkg.cfg.d/excludes
export DEBIAN_FRONTEND=noninteractive
apt-get update

install_deb
for f in /usr/bin/zpool-status-exporter \
    /usr/lib/systemd/system/zpool-status-exporter.service \
    /usr/lib/systemd/system/zpool-status-exporter-unprivileged.service \
    /usr/lib/sysusers.d/zpool-status-exporter.conf \
    "${config}" \
    /usr/share/man/man8/zpool-status-exporter.8.gz \
    /usr/share/doc/zpool-status-exporter/LICENSE \
    /usr/share/doc/zpool-status-exporter/third_party/go/LICENSE \
    /usr/share/doc/zpool-status-exporter/third_party/github.com/prometheus/client_golang/prometheus/NOTICE; do
    [ -f "${f}" ] || fail "not installed: ${f}"
done
[ ! -e /etc/sysconfig/zpool-status-exporter ] || fail "the RPM package's settings file is installed"
if ! getent passwd zpool_status_exporter > /dev/null || ! getent group zpool_status_exporter > /dev/null; then
    fail "the package did not create the zpool_status_exporter user and group"
fi
reported=$(zpool-status-exporter --version 2>&1 | head -n 1)
case ${reported} in
    "zpool-status-exporter, version ${version} "*) ;;
    *) fail "zpool-status-exporter reports '${reported}', not version ${version}" ;;
esac

# A removal and a reinstallation keep changed settings; a purge does not.
echo "# changed" >> "${config}"
apt-get remove -y zpool-status-exporter
[ ! -e /usr/bin/zpool-status-exporter ] || fail "still installed after apt-get remove"
install_deb
grep -q '^# changed$' "${config}" || fail "a reinstallation replaced ${config}"
apt-get purge -y zpool-status-exporter
[ ! -e "${config}" ] || fail "${config} is left after apt-get purge"
install_deb
rm -rf /var/lib/apt/lists/*
echo "zpool-status-exporter ${version}: install, version, remove, reinstall, and purge passed"
