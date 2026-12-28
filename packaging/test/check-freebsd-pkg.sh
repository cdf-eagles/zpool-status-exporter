#!/bin/sh
# Throwaway proof, never merged: run the three repositories' FreeBSD package
# scripts on this virtual machine, and install a package made as FreeBSD 15.2
# makes it.
set -eu

package=$1
packages_sha=2604c805b32e23f5bbc84b2aa8f039b36c34ff5b
findbig_sha=d93eff7a98388a97a3de3e7cff8ec293ca4f4cd6
top=$(pwd)
host=$(freebsd-version)
annotations() { pkg query -F "$1" '%At=%Av'; }

echo "R_HOST=${host} osversion=$(uname -U) pkg=$(pkg -v)"

echo "== exporter package built here"
echo "R_NATIVE_ANNOTATIONS=[$(annotations "$package")]"
pkg add "$package"
echo "R_NATIVE_INSTALLED=$(pkg query '%n-%v %q' zpool-status-exporter)"
pkg delete -y zpool-status-exporter

echo "== exporter package built as on 15.2"
env OSVERSION=1502000 sh packaging/freebsd/build-pkg.sh 0.0.1 \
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
env OSVERSION=1502000 pkg create -M build/control/+MANIFEST -p build/control/plist -r build/control/root -o build/control
echo "R_CONTROL_ANNOTATIONS=[$(annotations build/control/proof-control-0.0.1.pkg)]"
rc=0
pkg add build/control/proof-control-0.0.1.pkg < /dev/null || rc=$?
if pkg info -e proof-control; then
    echo "R_CONTROL=installed rc=${rc}"
    pkg delete -y proof-control
else
    echo "R_CONTROL=refused rc=${rc}"
fi

echo "== packages: scripts/test-freebsd-repository.sh"
mkdir -p build/packages build/findbig
fetch -q -o build/packages.tgz "https://github.com/cdf-eagles/packages/archive/${packages_sha}.tar.gz"
tar -xzf build/packages.tgz -C build/packages --strip-components 1
cd "${top}/build/packages"
sh scripts/test-freebsd-repository.sh

echo "== packages: the catalog of the released files, as Deploy builds it"
mkdir -p in site-out
fetch_release() {
    want=$(awk -v f="$4" '$3 == f { print $4 }' "sources/$2.txt")
    fetch -q -o "in/$4" "https://github.com/$1/$2/releases/download/$3/$4"
    [ -n "$want" ] && [ "$(sha256 -q "in/$4")" = "$want" ]
}
fetch_release cdf-eagles py-findbig v0.9.0 findbig-0.9.0.pkg
fetch_release cdf-eagles zpool-status-exporter v1.5.0 zpool-status-exporter-1.5.0.pkg
openssl genrsa -out proof.rsa 2048 2> /dev/null
openssl rsa -in proof.rsa -pubout -out proof.pub 2> /dev/null
PKG_KEY_FILE=proof.rsa PKG_PUBKEY="$(pwd)/proof.pub" SITE_URL="file://$(pwd)/site-out" \
    sh scripts/build-freebsd-repository.sh in site-out
mkdir -p /usr/local/etc/pkg/repos
cp site-out/packages.conf /usr/local/etc/pkg/repos/packages.conf
pkg update -f
pkg install -y findbig zpool-status-exporter
echo "R_CATALOG_INSTALLED=$(pkg query '%n-%v from %R;' findbig zpool-status-exporter | tr '\n' ' ')"
findbig --version
pkg delete -y findbig zpool-status-exporter
rm /usr/local/etc/pkg/repos/packages.conf

echo "== py-findbig: the Packages job's FreeBSD steps"
cd "$top"
fetch -q -o build/findbig.tgz "https://github.com/cdf-eagles/py-findbig/archive/${findbig_sha}.tar.gz"
tar -xzf build/findbig.tgz -C build/findbig --strip-components 1
cd "${top}/build/findbig"
version=$(python3 findbig.py --version | sed -n 's/^findbig\.py v//p')
mandoc -Tlint -Wwarning docs/findbig.1
env OSVERSION=1502000 sh packaging/freebsd/build-pkg.sh "$version" findbig.py pkg-out
echo "R_FINDBIG_ANNOTATIONS=[$(annotations "pkg-out/findbig-${version}.pkg")]"
pkg add "pkg-out/findbig-${version}.pkg" < /dev/null
sh packaging/test/check-installed.sh "$version" /usr/local/share/man/man1/findbig.1.gz
pkg delete -y findbig

echo "PROOF PASS on ${host}"
