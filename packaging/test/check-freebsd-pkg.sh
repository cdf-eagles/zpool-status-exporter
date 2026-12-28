#!/bin/sh
# Throwaway proof, never merged: install a package made as FreeBSD 15.2 makes
# it, beside a control that carries the 15.2 version annotation.
set -eu

package=$1
host=$(freebsd-version)
annotations() { pkg query -F "$1" '%At=%Av'; }
as152() { env ABI=FreeBSD:15:amd64 OSVERSION=1502000 "$@"; }

echo "R_HOST=${host} osversion=$(uname -U) pkg=$(pkg -v)"
echo "R_AS152_OSVERSION=$(as152 pkg config OSVERSION)"

echo "== exporter package built as on 15.2"
as152 sh packaging/freebsd/build-pkg.sh 0.0.1 \
    build/zpool-status-exporter-freebsd-amd64 build/licenses-test build/pkg152
echo "R_152_ANNOTATIONS=[$(annotations build/pkg152/zpool-status-exporter-0.0.1.pkg)]"
pkg add build/pkg152/zpool-status-exporter-0.0.1.pkg < /dev/null
echo "R_152_INSTALLED=$(pkg query '%n-%v %q' zpool-status-exporter)"
pkg delete -y zpool-status-exporter

echo "== control: a manifest without an ABI, built as on 15.2"
mkdir -p build/control/root/usr/local/share/proof
echo proof > build/control/root/usr/local/share/proof/file
cat > build/control/+MANIFEST <<'MANIFEST'
name: "proof-control"
origin: "sysutils/proof-control"
version: "0.0.1"
comment: "Control"
maintainer: "noreply@github.com"
www: "https://github.com/cdf-eagles"
prefix: "/usr/local"
desc: "Control"
MANIFEST
echo share/proof/file > build/control/plist
as152 pkg create -M build/control/+MANIFEST -p build/control/plist -r build/control/root -o build/control
echo "R_CONTROL_ANNOTATIONS=[$(annotations build/control/proof-control-0.0.1.pkg)]"
rc=0
pkg add build/control/proof-control-0.0.1.pkg < /dev/null || rc=$?
if pkg info -e proof-control; then
    echo "R_CONTROL=installed rc=${rc}"
    pkg delete -y proof-control
else
    echo "R_CONTROL=refused rc=${rc}"
fi

pkg add "$package"
pkg delete -y zpool-status-exporter
echo "PROOF PASS on ${host}"
