#!/bin/sh
#
# Build a FreeBSD package from a prebuilt binary and its license texts.
# Runs on FreeBSD only.
#
# Usage: build-pkg.sh <version> <path-to-freebsd-binary> <licenses-dir> <output-dir>
#
# <licenses-dir> holds the repository's LICENSE and the license and NOTICE
# texts of everything the binary links, as the release workflow collects
# them. They are installed under share/licenses/<name>-<version>, the
# directory FreeBSD's ports use for license texts.
#
# The version is taken from a Git tag. A leading "v" is removed, and a
# release candidate suffix is rewritten to the form pkg(8) accepts:
#
#   v1.2.0         -> 1.2.0
#   v1.2.0-rc.1    -> 1.2.0.r1

set -eu

if [ "$#" -ne 4 ]; then
    echo "usage: $0 <version> <path-to-freebsd-binary> <licenses-dir> <output-dir>" >&2
    exit 64
fi

version=$1
binary=$2
licenses=$3
outdir=$4

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "${here}/../.." && pwd)

version=${version#v}
version=$(printf '%s\n' "${version}" | sed -e 's/-rc\.\([0-9][0-9]*\)$/.r\1/')
case ${version} in
    *[!0-9A-Za-z._]* | '')
        echo "unsupported version: ${version}" >&2
        exit 65
        ;;
esac

if [ ! -f "${binary}" ]; then
    echo "binary not found: ${binary}" >&2
    exit 66
fi
if [ ! -f "${licenses}/LICENSE" ] || [ ! -f "${licenses}/third_party/go/LICENSE" ]; then
    echo "license texts not found in: ${licenses}" >&2
    exit 66
fi

stage=$(mktemp -d)
trap 'rm -rf "${stage}"' EXIT HUP INT TERM

install -d "${stage}/root/usr/local/bin" \
    "${stage}/root/usr/local/etc/rc.d" \
    "${stage}/root/usr/local/share/man/man8"
install -m 0555 "${binary}" "${stage}/root/usr/local/bin/zpool-status-exporter"
install -m 0555 "${here}/rc.d/zpool_status_exporter" \
    "${stage}/root/usr/local/etc/rc.d/zpool_status_exporter"
gzip -9nc "${root}/docs/zpool-status-exporter.8" \
    > "${stage}/root/usr/local/share/man/man8/zpool-status-exporter.8.gz"

licdir="share/licenses/zpool-status-exporter-${version}"
install -d "${stage}/root/usr/local/${licdir}"
cp -R "${licenses}/." "${stage}/root/usr/local/${licdir}/"
find "${stage}/root/usr/local/${licdir}" -type d -exec chmod 0755 {} +
find "${stage}/root/usr/local/${licdir}" -type f -exec chmod 0444 {} +

sed -e "s/%%VERSION%%/${version}/" "${here}/+MANIFEST.in" > "${stage}/+MANIFEST"

cat > "${stage}/plist" <<PLIST
@(root,wheel,0555) bin/zpool-status-exporter
@(root,wheel,0555) etc/rc.d/zpool_status_exporter
@(root,wheel,0444) share/man/man8/zpool-status-exporter.8.gz
PLIST
(cd "${stage}/root/usr/local" && find "${licdir}" -type f | LC_ALL=C sort) |
    sed -e 's/^/@(root,wheel,0444) /' >> "${stage}/plist"

mkdir -p "${outdir}"
pkg create -M "${stage}/+MANIFEST" -p "${stage}/plist" -r "${stage}/root" -o "${outdir}"
